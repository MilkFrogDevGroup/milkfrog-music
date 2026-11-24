package dev.mygo

import android.Manifest
import android.app.AlertDialog
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.util.Log

/** Opt-in platform API experiment, separate from the MediaStyle transport card.
 * The simulated music clock is labelled honestly; promotion remains the OS's decision.
 */
object LyricsDemoLiveUpdates {
    private const val CHANNEL = "milkfroge_demo_live_updates"
    private const val ID = 4108
    // Public Notification.EXTRA_REQUEST_PROMOTED_ONGOING, added in 36.1.
    // Using the documented extra lets this plugin compile against SDK 36.
    private const val REQUEST_PROMOTION = "android.requestPromotedOngoing"
    private const val BAKLAVA_1 = 3600001 // Build.VERSION_CODES_FULL.BAKLAVA_1
    var enabled = false
        private set
    private var error: String? = null
    private val manager get() = PluginHost.context.getSystemService(NotificationManager::class.java)

    fun supported(): Boolean = Build.VERSION.SDK_INT >= 36 && Build.VERSION.SDK_INT_FULL >= BAKLAVA_1

    fun canUpdate(): Boolean = enabled && supported() && manager.areNotificationsEnabled() &&
        manager.getNotificationChannel(CHANNEL)?.importance != NotificationManager.IMPORTANCE_NONE

    private fun channel() {
        manager.createNotificationChannel(NotificationChannel(
            CHANNEL, "Live Updates 兼容性测试", NotificationManager.IMPORTANCE_LOW
        ).apply {
            description = "模拟播放进度的 Android 官方实时通知实验；由系统决定是否显示胶囊"
            setSound(null, null)
            setShowBadge(false)
        })
    }

    fun disable() {
        enabled = false
        manager.cancel(ID)
        LyricsDemoPlaybackService.instance?.refreshLiveUpdate()
    }

    private fun status(): String {
        if (!supported()) return "当前 Android ${Build.VERSION.RELEASE}（API ${Build.VERSION.SDK_INT}）。\n" +
            "本测试需要 Android 16 的 36.1 平台或更新版本；当前系统继续使用原有媒体控制。"
        val posted = manager.activeNotifications.firstOrNull { it.id == ID }?.notification
        val promoted = posted != null && (posted.flags and Notification.FLAG_PROMOTED_ONGOING) != 0
        return "测试开关：${if (enabled) "开启" else "关闭"}\n" +
            "普通通知权限：${if (manager.areNotificationsEnabled()) "允许" else "未允许"}\n" +
            "系统允许提升：${if (manager.canPostPromotedNotifications()) "是" else "否"}\n" +
            "测试通知：${if (posted != null) "已发布" else "未发布（暂停时会移除）"}\n" +
            "通知结构可提升：${if (posted == null) "待发布" else if (posted.hasPromotableCharacteristics()) "是" else "否"}\n" +
            "系统实际已提升：${if (promoted) "是" else "否"}" +
            (error?.let { "\n发布失败：$it" } ?: "")
    }

    fun showControls() {
        val activity = PluginHost.activity ?: return
        val builder = AlertDialog.Builder(activity)
            .setTitle("Android Live Updates")
            .setMessage(status() + "\n\n独立 ProgressStyle 通知，跟随 UI demo 的模拟播放进度，无音频。" +
                "音乐 MediaStyle 不在官方可提升样式中，本实验不保证音乐场景获准显示胶囊。")
            .setNegativeButton("关闭", null)
        if (supported()) {
            builder.setPositiveButton(if (enabled) "结束测试" else "开始测试") { _, _ ->
                if (enabled) disable() else {
                    // Called only from the user's explicit Start action, never on launch.
                    PluginHost.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) { granted ->
                        if (granted) {
                            channel()
                            error = null
                            enabled = true
                            LyricsDemoPlaybackService.instance?.refreshLiveUpdate()
                        }
                        showControls()
                    }
                }
            }
            builder.setNeutralButton("通知设置") { _, _ ->
                activity.startActivity(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                    .putExtra(Settings.EXTRA_APP_PACKAGE, activity.packageName))
            }
        }
        builder.show()
    }

    fun update(title: String, artist: String, position: Long, duration: Long, playing: Boolean,
               content: PendingIntent?, pause: PendingIntent, next: PendingIntent, stop: PendingIntent) {
        if (!canUpdate() || !playing) {
            manager.cancel(ID)
            return
        }
        // All API 36 references are reached only after supported(). No backport or overlay.
        val scale = 1000
        val fraction = if (duration > 0) (position.toDouble() / duration).coerceIn(0.0, 1.0) else 0.0
        val seconds = position.coerceAtLeast(0) / 1000
        val clock = "%d:%02d".format(java.util.Locale.ROOT, seconds / 60, seconds % 60)
        val notification = Notification.Builder(PluginHost.context, CHANNEL)
            .setSmallIcon(android.R.drawable.ic_media_play)
            .setContentTitle("Live Updates · UI Demo")
            .setContentText("$title · $artist")
            .setSubText("模拟播放进度 · 无音频")
            .setContentIntent(content)
            .setCategory(Notification.CATEGORY_PROGRESS)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setShortCriticalText(clock)
            .addExtras(Bundle().apply { putBoolean(REQUEST_PROMOTION, true) })
            .setStyle(Notification.ProgressStyle()
                .setProgressSegments(listOf(Notification.ProgressStyle.Segment(scale)))
                .setProgress((fraction * scale).toInt()))
            .addAction(Notification.Action.Builder(android.R.drawable.ic_media_pause, "暂停", pause).build())
            .addAction(Notification.Action.Builder(android.R.drawable.ic_media_next, "下一首", next).build())
            .addAction(Notification.Action.Builder(android.R.drawable.ic_menu_close_clear_cancel, "结束测试", stop).build())
            .setDeleteIntent(stop)
            .build()
        try {
            manager.notify(ID, notification)
            error = null
        } catch (e: SecurityException) {
            error = e.message ?: "通知权限不足"
            Log.w("LyricsDemoLiveUpdates", "Notification rejected", e)
            disable()
        }
    }
}
