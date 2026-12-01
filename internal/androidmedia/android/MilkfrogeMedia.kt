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
import org.json.JSONObject

private const val START_PLAYBACK = "milkfroge.media.start"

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
        private const val ACTION = "milkfroge.media."
    }
    private lateinit var session: MediaSession
    private lateinit var audio: AudioManager
    private lateinit var focus: AudioFocusRequest
    private lateinit var wake: PowerManager.WakeLock
    private var state = JSONObject()
    private var artwork: Bitmap? = null
    private var coverBytes = ""
    private var active = false
    private var foreground = false
    private var focused = false
    private var resumeOnFocus = false
    private var destroyed = false
    private val noisy = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            if (intent?.action == AudioManager.ACTION_AUDIO_BECOMING_NOISY) {
                resumeOnFocus = false
                command("pause")
            }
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
        val attributes = AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC).build()
        focus = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
            .setAudioAttributes(attributes).setWillPauseWhenDucked(true)
            .setOnAudioFocusChangeListener { change ->
                when (change) {
                    AudioManager.AUDIOFOCUS_GAIN -> {
                        focused = true
                        if (resumeOnFocus) { resumeOnFocus = false; command("play") }
                    }
                    AudioManager.AUDIOFOCUS_LOSS -> {
                        focused = false; resumeOnFocus = false; command("pause")
                    }
                    AudioManager.AUDIOFOCUS_LOSS_TRANSIENT,
                    AudioManager.AUDIOFOCUS_LOSS_TRANSIENT_CAN_DUCK -> {
                        focused = false; resumeOnFocus = active; command("pause")
                    }
                }
            }.build()
        session = MediaSession(this, applicationInfo.loadLabel(packageManager).toString()).apply {
            setFlags(MediaSession.FLAG_HANDLES_MEDIA_BUTTONS or MediaSession.FLAG_HANDLES_TRANSPORT_CONTROLS)
            setPlaybackToLocal(attributes)
            setCallback(object : MediaSession.Callback() {
                override fun onPlay() { command("play") }
                override fun onPause() { resumeOnFocus = false; command("pause") }
                override fun onStop() { resumeOnFocus = false; command("pause") }
                override fun onSkipToNext() { command("next") }
                override fun onSkipToPrevious() { command("previous") }
                override fun onSeekTo(pos: Long) { command("seek", pos) }
            })
            isActive = true
        }
        if (Build.VERSION.SDK_INT >= 33) registerReceiver(noisy,
            IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY), Context.RECEIVER_NOT_EXPORTED)
        else @Suppress("DEPRECATION") registerReceiver(noisy, IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY))
    }

    private fun command(action: String, position: Long = 0) {
        PluginHost.emit("milkfrogeMedia", "command", JSONObject()
            .put("action", action).put("id", state.optString("id")).put("position", position))
    }

    fun update(next: JSONObject) {
        if (destroyed) return
        if (next.optString("id").isEmpty()) { shutdown(); return }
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
        active = state.optBoolean("active")
        if (metadataChanged) session.setMetadata(MediaMetadata.Builder()
            .putString(MediaMetadata.METADATA_KEY_MEDIA_ID, state.optString("id"))
            .putString(MediaMetadata.METADATA_KEY_TITLE, state.optString("title"))
            .putString(MediaMetadata.METADATA_KEY_ARTIST, state.optString("artist"))
            .putString(MediaMetadata.METADATA_KEY_ALBUM, state.optString("album"))
            .putLong(MediaMetadata.METADATA_KEY_DURATION, state.optLong("duration"))
            .putBitmap(MediaMetadata.METADATA_KEY_ART, artwork)
            .putBitmap(MediaMetadata.METADATA_KEY_ALBUM_ART, artwork).build())
        val buffering = active && state.optBoolean("buffering")
        val status = if (!active) PlaybackState.STATE_PAUSED else if (buffering)
            PlaybackState.STATE_BUFFERING else PlaybackState.STATE_PLAYING
        session.setPlaybackState(PlaybackState.Builder()
            .setActions(PlaybackState.ACTION_PLAY or PlaybackState.ACTION_PAUSE or
                PlaybackState.ACTION_PLAY_PAUSE or PlaybackState.ACTION_STOP or
                PlaybackState.ACTION_SKIP_TO_PREVIOUS or PlaybackState.ACTION_SKIP_TO_NEXT or PlaybackState.ACTION_SEEK_TO)
            .setState(status, state.optLong("position"), if (active && !buffering) 1f else 0f,
                SystemClock.elapsedRealtime()).build())
        val notification = notification()
        if (active) {
            promote(notification)
            // Held through buffering/track changes; no UI, Activity or screen dependency.
            if (!wake.isHeld) wake.acquire()
            if (!focused && !resumeOnFocus) {
                focused = audio.requestAudioFocus(focus) == AudioManager.AUDIOFOCUS_REQUEST_GRANTED
                if (!focused) command("pause")
            }
        } else {
            if (wake.isHeld) wake.release()
            if (!resumeOnFocus) { audio.abandonAudioFocusRequest(focus); focused = false }
            if (foreground) stopForeground(STOP_FOREGROUND_DETACH)
            foreground = false
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification)
        }
    }

    private fun promote(notification: Notification) {
        if (Build.VERSION.SDK_INT >= 29) startForeground(NOTIFICATION, notification,
            ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)
        else startForeground(NOTIFICATION, notification)
        foreground = true
    }

    private fun action(name: String): PendingIntent = PendingIntent.getService(this, name.hashCode(),
        Intent(this, MilkfrogePlaybackService::class.java).setAction(ACTION + name),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)

    private fun notification(state: JSONObject = this.state): Notification {
        val active = state.optBoolean("active")
        val launch = packageManager.getLaunchIntentForPackage(packageName)?.let {
            it.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            PendingIntent.getActivity(this, 0, it, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        }
        return Notification.Builder(this, CHANNEL)
            // Follow the packaged app icon; album art stays the current song's cover.
            .setSmallIcon(applicationInfo.icon).setContentTitle(state.optString("title"))
            .setContentText(state.optString("artist")).setLargeIcon(artwork).setContentIntent(launch)
            .setCategory(Notification.CATEGORY_TRANSPORT).setVisibility(Notification.VISIBILITY_PUBLIC)
            .setOnlyAlertOnce(true).setShowWhen(false).setOngoing(active)
            .addAction(Notification.Action.Builder(android.R.drawable.ic_media_previous, "上一首", action("previous")).build())
            .addAction(Notification.Action.Builder(if (active) android.R.drawable.ic_media_pause else android.R.drawable.ic_media_play,
                if (active) "暂停" else "播放", action(if (active) "pause" else "play")).build())
            .addAction(Notification.Action.Builder(android.R.drawable.ic_media_next, "下一首", action("next")).build())
            .setStyle(Notification.MediaStyle().setMediaSession(session.sessionToken).setShowActionsInCompactView(0, 1, 2)).build()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == START_PLAYBACK) {
            val next = MilkfrogeMediaPlugin.takePendingStart() ?: JSONObject()
            // Honor the foreground start before decoding artwork, even if the
            // latest snapshot already paused playback or cleared the queue.
            promote(notification(next))
            update(next)
        } else intent?.action?.takeIf { it.startsWith(ACTION) }?.removePrefix(ACTION)?.let {
            resumeOnFocus = false
            command(it)
        }
        // A force-stop/process death must never resume a stale Go queue.
        return START_NOT_STICKY
    }
    override fun onTaskRemoved(rootIntent: Intent?) { if (!active) shutdown() }
    fun shutdown() {
        if (destroyed) return
        destroyed = true
        if (wake.isHeld) wake.release()
        audio.abandonAudioFocusRequest(focus)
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
