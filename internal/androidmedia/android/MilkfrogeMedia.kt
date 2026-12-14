package dev.mygo

import android.app.*
import android.content.*
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.media.*
import android.media.session.MediaSession
import android.media.session.PlaybackState
import android.os.*
import android.util.Base64
import android.util.Log
import org.json.JSONObject

private const val START_PLAYBACK = "milkfroge.media.start"
private const val TAG = "MilkFrogMedia"

private fun sendCommand(action: String, id: String, position: Long = 0, serial: Long = 0) {
    PluginHost.emit("milkfrogeMedia", "command", JSONObject()
        .put("action", action).put("id", id).put("position", position).put("serial", serial))
}

/** One service owns the system session; audio stays in the existing Go player. */
class MilkfrogeMediaPlugin : MyGoPlugin {
    companion object {
        // Both components run on the same main thread. Keep the latest snapshot
        // here so a large cover never travels through Binder in the start Intent.
        private var pendingStart: JSONObject? = null
        internal fun takePendingStart(): JSONObject? = pendingStart.also { pendingStart = null }
    }
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        try {
            when (method) {
                "diagnosticsDirectory" -> {
                    val context = PluginHost.context
                    reply.success((context.getExternalFilesDir(null) ?: context.filesDir).absolutePath)
                }
                "update" -> {
                    val running = MilkfrogePlaybackService.instance
                    when {
                        pendingStart != null -> pendingStart = args
                        running != null -> running.update(args)
                        args.optBoolean("active") -> {
                            pendingStart = args
                            try {
                                PluginHost.context.startForegroundService(Intent(PluginHost.context,
                                    MilkfrogePlaybackService::class.java).setAction(START_PLAYBACK))
                            } catch (e: Exception) {
                                pendingStart = null
                                sendCommand("pause", args.optString("id"))
                                throw e
                            }
                        }
                    }
                    reply.success(null)
                }
                "close" -> {
                    if (pendingStart != null) pendingStart = JSONObject()
                    else MilkfrogePlaybackService.instance?.shutdown()
                    reply.success(null)
                }
                else -> reply.failure(PluginFailure("NoMethod", method))
            }
        } catch (e: Exception) { reply.failure(PluginFailure("MediaSession", e.toString())) }
    }
}

class MilkfrogePlaybackService : Service() {
    companion object {
        var instance: MilkfrogePlaybackService? = null
            private set
        private const val CHANNEL = "milkfroge_playback"
        private const val NOTIFICATION = 4108
        private const val PAUSED_FOREGROUND_TIMEOUT_MS = 10 * 60_000L
        private const val ACTION = "milkfroge.media."
        private var nextSerial = 0L
    }
    private lateinit var session: MediaSession
    private lateinit var audio: AudioManager
    private lateinit var attributes: AudioAttributes
    private var focusRequest: AudioFocusRequest? = null
    private lateinit var wake: PowerManager.WakeLock
    private var state = JSONObject()
    private var position = 0L
    private var positionAt = 0L
    private var advancing = false
    private var artwork: Bitmap? = null
    private var coverBytes = ""
    private val active get() = state.optBoolean("active")
    private val trackID get() = state.optString("id")
    private var foreground = false
    private var foregroundHadFocus = false
    private var destroyed = false
    private val handler = Handler(Looper.getMainLooper())
    private val leavePausedForeground = Runnable { leaveForeground() }
    private var focusRetry: Runnable? = null
    private var lastCommand = 0L
    private var awaitingCommand = false
    private var requestedPlay = false
    private val wantsPlayback get() = if (awaitingCommand) requestedPlay else active
    private val focus = PlaybackFocus(
        pause = { sendTransport("pause") },
        resume = { sendTransport("play") },
        setDucked = { sendCommand(if (it) "duck" else "unduck", trackID) },
    )
    private val noisy = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            if (intent?.action == AudioManager.ACTION_AUDIO_BECOMING_NOISY &&
                (wantsPlayback || focusRetry != null || focus.interrupted)) transport("pause")
        }
    }

    override fun onCreate() {
        super.onCreate()
        instance = this
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL, "音乐播放", NotificationManager.IMPORTANCE_LOW))
        wake = getSystemService(PowerManager::class.java).newWakeLock(
            PowerManager.PARTIAL_WAKE_LOCK, "$packageName:playback").apply { setReferenceCounted(false) }
        audio = getSystemService(AudioManager::class.java)
        attributes = AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC).build()
        session = MediaSession(this, applicationInfo.loadLabel(packageManager).toString()).apply {
            setFlags(MediaSession.FLAG_HANDLES_MEDIA_BUTTONS or MediaSession.FLAG_HANDLES_TRANSPORT_CONTROLS)
            setPlaybackToLocal(attributes)
            setCallback(object : MediaSession.Callback() {
                override fun onPlay() = transport("play")
                override fun onPause() = transport("pause")
                override fun onStop() = transport("stop")
                override fun onSkipToNext() = transport("next")
                override fun onSkipToPrevious() = transport("previous")
                override fun onSeekTo(pos: Long) = sendCommand("seek", trackID, pos)
            }, handler)
            isActive = true
        }
        if (Build.VERSION.SDK_INT >= 33) registerReceiver(noisy,
            IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY), Context.RECEIVER_NOT_EXPORTED)
        else @Suppress("DEPRECATION") registerReceiver(noisy, IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY))
    }

    private fun transport(action: String) {
        if (destroyed || trackID.isEmpty()) return
        when (action) {
            "play", "next", "previous" -> startWithFocus(action)
            "pause", "stop" -> {
                cancelFocusRetry()
                releaseFocus() // A user pause, stop or unplug cancels automatic resume.
                if (action == "stop") foregroundHadFocus = false
                sendTransport("pause")
                render()
            }
        }
    }

    private fun beginTransport(playing: Boolean): Long {
        lastCommand = ++nextSerial
        awaitingCommand = true
        requestedPlay = playing
        return lastCommand
    }

    private fun sendTransport(action: String) {
        sendCommand(action, trackID, serial = beginTransport(action != "pause"))
    }

    private fun startWithFocus(action: String?) {
        cancelFocusRetry()
        if (action != null && focus.interrupted) releaseFocus() // An explicit play replaces the old focus wait.
        // Reserve the command before retrying focus, so an acknowledgement of
        // an earlier Pause can't cancel a newer Play that's still waiting.
        val serial = if (action == null) 0L else beginTransport(playing = true)
        // On Android 15 a locked/background app cannot get focus until its
        // media service is foreground. Do it in the system control callback,
        // not later when Go publishes a playback snapshot.
        if (!promote(notification(playing = true))) {
            focusFailed()
            return
        }
        fun attempt(retries: Int) {
            if (acquireFocus()) {
                if (action != null) sendCommand(action, trackID, serial = serial)
            } else if (retries > 0) {
                // Give the process's new foreground status time to reach AudioService.
                focusRetry = Runnable {
                    focusRetry = null
                    attempt(retries - 1)
                }.also { handler.postDelayed(it, 120L) }
            } else {
                focusFailed()
                return
            }
            render()
        }
        attempt(2)
    }

    private fun acquireFocus(): Boolean {
        if (focus.held) return true
        lateinit var request: AudioFocusRequest
        request = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
            .setAudioAttributes(attributes)
            .setWillPauseWhenDucked(false)
            .setOnAudioFocusChangeListener({ change ->
                // Ignore callbacks from a request already abandoned/replaced.
                if (focusRequest !== request) return@setOnAudioFocusChangeListener
                when (change) {
                    AudioManager.AUDIOFOCUS_GAIN -> {
                        val resuming = focus.interrupted
                        focus.gained()
                        if (!resuming) return@setOnAudioFocusChangeListener
                    }
                    AudioManager.AUDIOFOCUS_LOSS_TRANSIENT_CAN_DUCK -> {
                        focus.duck()
                        return@setOnAudioFocusChangeListener
                    }
                    AudioManager.AUDIOFOCUS_LOSS_TRANSIENT -> focus.lost(true, wantsPlayback)
                    AudioManager.AUDIOFOCUS_LOSS -> {
                        cancelFocusRetry()
                        focus.lost(false, wantsPlayback)
                        releaseFocus()
                    }
                }
                render()
            }, handler).build()
        if (audio.requestAudioFocus(request) != AudioManager.AUDIOFOCUS_REQUEST_GRANTED) return false
        focusRequest = request
        foregroundHadFocus = true
        focus.acquired()
        return true
    }

    private fun releaseFocus() {
        val request = focusRequest
        focusRequest = null
        focus.released()
        if (request != null) audio.abandonAudioFocusRequest(request)
    }

    private fun cancelFocusRetry() {
        focusRetry?.let { handler.removeCallbacks(it) }
        focusRetry = null
    }

    private fun focusFailed() {
        Log.w(TAG, "Could not start playback with audio focus")
        foregroundHadFocus = false
        releaseFocus()
        if (wantsPlayback) sendTransport("pause")
        render()
    }

    fun update(next: JSONObject) {
        // A snapshot already in flight must not undo the foreground promotion
        // or abandon the focus just acquired for a pending lock-screen command.
        if (destroyed || next.optLong("serial") < lastCommand) return
        awaitingCommand = false
        if (next.optString("id").isEmpty()) { shutdown(); return }
        if ((active && !next.optBoolean("active")) || trackID != next.optString("id")) cancelFocusRetry()
        val cover = next.optString("cover")
        if (cover != coverBytes) {
            artwork = if (cover.isEmpty()) null else {
                val bytes = Base64.decode(cover, Base64.DEFAULT)
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
            }
            coverBytes = cover
        }
        val metadataChanged = state.optString("id") != next.optString("id") ||
            state.optString("title") != next.optString("title") ||
            state.optString("artist") != next.optString("artist") ||
            state.optString("album") != next.optString("album") ||
            state.optLong("duration") != next.optLong("duration") || state.optString("cover") != cover
        state = next
        position = state.optLong("position")
        positionAt = SystemClock.elapsedRealtime()
        advancing = false
        if (metadataChanged) session.setMetadata(MediaMetadata.Builder()
            .putString(MediaMetadata.METADATA_KEY_MEDIA_ID, state.optString("id"))
            .putString(MediaMetadata.METADATA_KEY_TITLE, state.optString("title"))
            .putString(MediaMetadata.METADATA_KEY_ARTIST, state.optString("artist"))
            .putString(MediaMetadata.METADATA_KEY_ALBUM, state.optString("album"))
            .putLong(MediaMetadata.METADATA_KEY_DURATION, state.optLong("duration"))
            .putBitmap(MediaMetadata.METADATA_KEY_ART, artwork)
            .putBitmap(MediaMetadata.METADATA_KEY_ALBUM_ART, artwork).build())
        when {
            // An update isn't a system Play press. Don't take focus away from
            // a call or other interruption just because Go tried to play.
            active && focus.interrupted -> { sendTransport("pause"); render() }
            active && !focus.held && focusRetry == null -> startWithFocus(null)
            else -> render()
        }
    }

    private fun render() {
        val playing = wantsPlayback || focusRetry != null
        val buffering = playing && (focusRetry != null || awaitingCommand || state.optBoolean("buffering"))
        val status = if (!playing) PlaybackState.STATE_PAUSED else if (buffering)
            PlaybackState.STATE_BUFFERING else PlaybackState.STATE_PLAYING
        val now = SystemClock.elapsedRealtime()
        if (advancing) position += now - positionAt
        val duration = state.optLong("duration")
        if (duration > 0) position = minOf(position, duration)
        positionAt = now
        advancing = playing && !buffering
        session.setPlaybackState(PlaybackState.Builder()
            .setActions(PlaybackState.ACTION_PLAY or PlaybackState.ACTION_PAUSE or
                PlaybackState.ACTION_PLAY_PAUSE or PlaybackState.ACTION_STOP or
                PlaybackState.ACTION_SKIP_TO_PREVIOUS or PlaybackState.ACTION_SKIP_TO_NEXT or PlaybackState.ACTION_SEEK_TO)
            .setState(status, position, if (advancing) 1f else 0f, now).build())
        if (playing || focus.interrupted) handler.removeCallbacks(leavePausedForeground)
        if (playing) {
            // Hold through buffering/track changes; no Activity or screen dependency.
            if (!wake.isHeld) wake.acquire()
        } else {
            if (wake.isHeld) wake.release()
            if (!focus.interrupted) {
                releaseFocus()
                // Some Android 15+ builds let System UI start a media FGS but
                // deny audio focus if it was promoted from the lock screen.
                // Keep the existing, eligible service across a normal pause.
                // As in Media3, release it after 10 minutes of paused playback.
                if (foreground && foregroundHadFocus && Build.VERSION.SDK_INT >= 35) {
                    if (!handler.hasCallbacks(leavePausedForeground)) {
                        handler.postDelayed(leavePausedForeground, PAUSED_FOREGROUND_TIMEOUT_MS)
                    }
                } else leaveForeground()
            }
        }
        getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification(playing = playing))
    }

    private fun leaveForeground() {
        handler.removeCallbacks(leavePausedForeground)
        if (foreground) stopForeground(STOP_FOREGROUND_DETACH)
        foreground = false
        foregroundHadFocus = false
    }

    private fun promote(notification: Notification): Boolean {
        if (foreground) return true
        try {
            if (Build.VERSION.SDK_INT >= 29) startForeground(NOTIFICATION, notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)
            else startForeground(NOTIFICATION, notification)
        } catch (e: RuntimeException) {
            Log.w(TAG, "Media foreground start was rejected", e)
            return false
        }
        foreground = true
        return true
    }

    private fun action(name: String): PendingIntent = PendingIntent.getService(this, name.hashCode(),
        Intent(this, MilkfrogePlaybackService::class.java).setAction(ACTION + name),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)

    private fun notification(state: JSONObject = this.state, playing: Boolean = state.optBoolean("active")): Notification {
        val launch = packageManager.getLaunchIntentForPackage(packageName)?.let {
            it.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            PendingIntent.getActivity(this, 0, it, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        }
        val builder = Notification.Builder(this, CHANNEL)
        // The slot is monochrome, so it takes the launcher icon's silhouette
        // rather than the icon itself; album art stays the song's cover.
        val icon = notificationIcon(this)
        if (icon != null) builder.setSmallIcon(icon) else builder.setSmallIcon(applicationInfo.icon)
        return builder.setContentTitle(state.optString("title"))
            .setContentText(state.optString("artist")).setLargeIcon(artwork).setContentIntent(launch)
            .setCategory(Notification.CATEGORY_TRANSPORT).setVisibility(Notification.VISIBILITY_PUBLIC)
            .setOnlyAlertOnce(true).setShowWhen(false).setOngoing(playing)
            .addAction(Notification.Action.Builder(android.R.drawable.ic_media_previous, "上一首", action("previous")).build())
            .addAction(Notification.Action.Builder(if (playing) android.R.drawable.ic_media_pause else android.R.drawable.ic_media_play,
                if (playing) "暂停" else "播放", action(if (playing) "pause" else "play")).build())
            .addAction(Notification.Action.Builder(android.R.drawable.ic_media_next, "下一首", action("next")).build())
            .setStyle(Notification.MediaStyle().setMediaSession(session.sessionToken).setShowActionsInCompactView(0, 1, 2)).build()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == START_PLAYBACK) {
            val next = MilkfrogeMediaPlugin.takePendingStart() ?: JSONObject()
            // Honor the foreground start before decoding artwork, even if the
            // latest snapshot already paused playback or cleared the queue.
            if (promote(notification(next))) update(next)
            else {
                if (next.optBoolean("active")) sendCommand("pause", next.optString("id"))
                shutdown()
            }
        } else {
            intent?.action?.takeIf { it.startsWith(ACTION) }?.removePrefix(ACTION)?.let(::transport)
            if (trackID.isEmpty()) shutdown()
        }
        // A force-stop/process death must never resume a stale Go queue.
        return START_NOT_STICKY
    }
    override fun onTaskRemoved(rootIntent: Intent?) {
        if (!wantsPlayback && focusRetry == null && !focus.interrupted) shutdown()
    }
    fun shutdown() {
        if (destroyed) return
        destroyed = true
        handler.removeCallbacks(leavePausedForeground)
        cancelFocusRetry()
        if (wake.isHeld) wake.release()
        releaseFocus()
        unregisterReceiver(noisy)
        session.isActive = false
        session.release()
        stopForeground(STOP_FOREGROUND_REMOVE)
        getSystemService(NotificationManager::class.java).cancel(NOTIFICATION)
        instance = null
        stopSelf()
    }
    override fun onDestroy() { shutdown(); super.onDestroy() }
    override fun onBind(intent: Intent?): IBinder? = null
}
