package dev.mygo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.media.AudioAttributes
import android.media.MediaMetadata
import android.media.session.MediaSession
import android.media.session.PlaybackState
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.SystemClock
import android.util.Base64
import org.json.JSONObject

/** Only the UI demo imports this plugin. No changes to MyGo or the real player. */
class LyricsDemoMediaPlugin : MyGoPlugin {
    companion object {
        var artwork: Bitmap? = null
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        try {
            when (method) {
                "update" -> {
                    if (args.has("cover")) {
                        val bytes = Base64.decode(args.getString("cover"), Base64.DEFAULT)
                        artwork = BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
                    }
                    args.remove("cover")
                    val running = LyricsDemoPlaybackService.instance
                    if (running != null) {
                        running.update(args)
                    } else if (args.optBoolean("playing")) {
                        // Go calls this only after a foreground launch or a media
                        // transport action. Never resurrect playback after a kill.
                        PluginHost.context.startForegroundService(
                            Intent(PluginHost.context, LyricsDemoPlaybackService::class.java)
                                .putExtra("state", args.toString())
                        )
                    }
                    reply.success(null)
                }
                "systemColors" -> {
                    reply.success(LyricsDemoColors.read())
                }
                "liveUpdates" -> {
                    LyricsDemoLiveUpdates.showControls()
                    reply.success(null)
                }
                "close" -> {
                    LyricsDemoPlaybackService.instance?.shutdown(false)
                    artwork = null
                    reply.success(null)
                }
                else -> reply.failure(PluginFailure("NoMethod", method))
            }
        } catch (e: Exception) {
            reply.failure(PluginFailure("MediaSession", e.message ?: e.toString()))
        }
    }
}

/** Owns the session and simulated-clock deadline independently of the Activity.
 * There is deliberately no audio, audio focus request or overlay permission.
 */
class LyricsDemoPlaybackService : Service() {
    companion object {
        var instance: LyricsDemoPlaybackService? = null
            private set
        private const val CHANNEL = "milkfroge_demo_playback"
        private const val NOTIFICATION = 4107
        private const val ACTION = "milkfroge.demo.media."
    }

    private lateinit var session: MediaSession
    private val handler = Handler(Looper.getMainLooper())
    private var state = JSONObject()
    private var position = 0L
    private var updated = 0L
    private var playing = false
    private var foreground = false
    private var metadataID = ""
    private var metadataArt: Bitmap? = null
    private var destroyed = false
    private val ended = Runnable { command("ended") }
    private val liveTick = Runnable { refreshLiveUpdate() }

    fun refreshLiveUpdate() {
        handler.removeCallbacks(liveTick)
        if (destroyed) return
        LyricsDemoLiveUpdates.update(state.optString("title"), state.optString("artist"),
            currentPosition(), state.optLong("duration"), playing, launchIntent(),
            action("pause"), action("next"), action("live-stop"))
        if (playing && LyricsDemoLiveUpdates.canUpdate()) handler.postDelayed(liveTick, 5000L)
    }

    override fun onCreate() {
        super.onCreate()
        instance = this
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(NotificationChannel(
            CHANNEL, "演示播放控制", NotificationManager.IMPORTANCE_LOW
        ).apply {
            description = "Milkfroge UI demo 的系统媒体控制（无音频）"
            setSound(null, null)
            setShowBadge(false)
        })
        session = MediaSession(this, "Milkfroge Music · Demo")
        session.setCallback(object : MediaSession.Callback() {
            override fun onPlay() = command("play")
            override fun onPause() = command("pause")
            override fun onStop() = shutdown(true)
            override fun onSkipToNext() = command("next")
            override fun onSkipToPrevious() = command("previous")
            override fun onSeekTo(pos: Long) = command("seek", pos)
        }, handler)
        session.setPlaybackToLocal(AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC).build())
        launchIntent()?.let { session.setSessionActivity(it) }
        session.isActive = true
    }

    private fun currentPosition(): Long = (position +
        if (playing) SystemClock.elapsedRealtime() - updated else 0L
    ).coerceIn(0L, state.optLong("duration").coerceAtLeast(0L))

    private fun command(action: String, pos: Long = currentPosition()) {
        if (destroyed) return
        PluginHost.emit("lyricsDemoMedia", "command", JSONObject()
            .put("action", action).put("position", pos)
            .put("revision", state.optLong("revision")))
    }

    fun update(next: JSONObject) {
        if (destroyed) return
        state = next
        playing = state.optBoolean("playing")
        position = state.optLong("position")
        updated = SystemClock.elapsedRealtime()
        val id = state.optString("id")
        if (id != metadataID || metadataArt !== LyricsDemoMediaPlugin.artwork) {
            metadataID = id
            metadataArt = LyricsDemoMediaPlugin.artwork
            session.setMetadata(MediaMetadata.Builder()
                .putString(MediaMetadata.METADATA_KEY_MEDIA_ID, id)
                .putString(MediaMetadata.METADATA_KEY_TITLE, state.optString("title"))
                .putString(MediaMetadata.METADATA_KEY_ARTIST, state.optString("artist"))
                .putString(MediaMetadata.METADATA_KEY_ALBUM, "Milkfroge · UI Demo")
                .putLong(MediaMetadata.METADATA_KEY_DURATION, state.optLong("duration"))
                .putBitmap(MediaMetadata.METADATA_KEY_ART, metadataArt)
                .putBitmap(MediaMetadata.METADATA_KEY_ALBUM_ART, metadataArt)
                .build())
        }
        session.setPlaybackState(PlaybackState.Builder()
            .setActions(PlaybackState.ACTION_PLAY or PlaybackState.ACTION_PAUSE or
                PlaybackState.ACTION_PLAY_PAUSE or PlaybackState.ACTION_STOP or
                PlaybackState.ACTION_SKIP_TO_PREVIOUS or PlaybackState.ACTION_SKIP_TO_NEXT or
                PlaybackState.ACTION_SEEK_TO)
            .setState(if (playing) PlaybackState.STATE_PLAYING else PlaybackState.STATE_PAUSED,
                position, if (playing) 1f else 0f, updated).build())
        handler.removeCallbacks(ended)
        if (playing) handler.postDelayed(ended, (state.optLong("duration") - position).coerceAtLeast(1L))
        val notification = notification()
        if (playing) {
            if (Build.VERSION.SDK_INT >= 29) {
                startForeground(NOTIFICATION, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)
            } else {
                startForeground(NOTIFICATION, notification)
            }
            foreground = true
        } else {
            if (foreground) stopForeground(STOP_FOREGROUND_DETACH)
            foreground = false
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification)
        }
        refreshLiveUpdate()
    }

    private fun launchIntent(): PendingIntent? = packageManager.getLaunchIntentForPackage(packageName)?.let {
        it.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        PendingIntent.getActivity(this, 0, it, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
    }

    private fun action(name: String): PendingIntent = PendingIntent.getService(this, name.hashCode(),
        Intent(this, LyricsDemoPlaybackService::class.java).setAction(ACTION + name),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)

    private fun notification(): Notification {
        val builder = Notification.Builder(this, CHANNEL)
            .setSmallIcon(android.R.drawable.ic_media_play)
            .setContentTitle(state.optString("title"))
            .setContentText(state.optString("artist"))
            .setSubText("UI Demo · 无音频")
            .setLargeIcon(LyricsDemoMediaPlugin.artwork)
            .setContentIntent(launchIntent())
            .setDeleteIntent(action("stop"))
            .setCategory(Notification.CATEGORY_TRANSPORT)
            .setVisibility(Notification.VISIBILITY_PUBLIC)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setOngoing(playing)
            .addAction(Notification.Action.Builder(android.R.drawable.ic_media_previous, "上一首", action("previous")).build())
            .addAction(Notification.Action.Builder(
                if (playing) android.R.drawable.ic_media_pause else android.R.drawable.ic_media_play,
                if (playing) "暂停" else "播放", action(if (playing) "pause" else "play")).build())
            .addAction(Notification.Action.Builder(android.R.drawable.ic_media_next, "下一首", action("next")).build())
            .setStyle(Notification.MediaStyle().setMediaSession(session.sessionToken).setShowActionsInCompactView(0, 1, 2))
        return builder.build()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        intent?.getStringExtra("state")?.let { update(JSONObject(it)) }
        intent?.action?.removePrefix(ACTION)?.let {
            when (it) {
                "stop" -> shutdown(true)
                "live-stop" -> LyricsDemoLiveUpdates.disable()
                else -> command(it)
            }
        }
        return START_NOT_STICKY
    }

    // A paused demo can be dismissed. A playing clock survives leaving Recents,
    // but is intentionally not restored after process death or a force-stop.
    override fun onTaskRemoved(rootIntent: Intent?) {
        if (!playing) shutdown(true)
    }

    fun shutdown(notifyGo: Boolean) {
        if (destroyed) return
        if (notifyGo) command("stop")
        destroyed = true
        LyricsDemoLiveUpdates.disable()
        handler.removeCallbacks(liveTick)
        handler.removeCallbacks(ended)
        session.isActive = false
        session.release()
        stopForeground(STOP_FOREGROUND_REMOVE)
        getSystemService(NotificationManager::class.java).cancel(NOTIFICATION)
        instance = null
        stopSelf()
    }

    override fun onDestroy() {
        shutdown(true)
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null
}
