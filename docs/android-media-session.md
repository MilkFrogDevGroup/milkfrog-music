# Android 后台播放与系统媒体通知接入调研

核对日期：2026-11-19。当时项目锁定 MyGo `v0.10.1-0.20261117192013-e88574c82acc`（2026-12-03 已升到 `v0.11.1`）。另已将上游源码克隆至 `/mnt/data/Linux/github/mygo`，当前 checkout 为 `400ba3b`；本次没有升级主项目依赖。

## 结论

要显示通知栏/锁屏的系统播放卡片，应接入 **Media3 MediaSessionService + MediaSession**。这属于 Android 媒体服务，不需要悬浮窗权限，也不必创建独立 Linux/Android 进程。Service 与 Activity 可以在同一进程内，播放生命周期由服务负责。

`MediaSessionService` 默认自动发布和更新 MediaStyle 媒体通知。会话提供标题、歌手、封面、播放状态、时长、位置及可用命令；系统据此显示播放/暂停、上一首、下一首和进度等控件。点击通知通过 session activity 回到应用。系统卡片的外观和动作位置受 Android 版本及厂商系统控制，不能把应用内的完整歌词页直接搬进去。[1][5]

当前独立 demo 只验证 UI，使用模拟时钟，没有声音、服务或系统播放卡片。下面是后续真实播放器的接入方案，并非已实现功能。

## 当前代码具备什么，缺什么

项目 `internal/player/player.go` 的 `New` 已注册 `mygo.NowPlaying.OnCommand`，处理播放、暂停、切歌、定位；`announce` 和 `sync` 已提交曲目信息和播放状态。

但锁定 MyGo 版本中：

- `nowplaying_other.go` 在 Android 上提供空的 `linkNowPlaying`。
- `internal/mobile/backend.go` 沿用 unsupported backend 的 NowPlaying；`internal/unsupported/unsupported.go` 的实现不发布系统媒体信息。
- `internal/mobile/android/mygo/src/main/java/dev/mygo/Sound.kt` 只有 AudioTrack 的打开、写 PCM 和关闭，没有 MediaSession、播放服务或音频焦点管理。

因此，给 `mygo.NowPlaying.Set` 再增加几次调用无法让当前 Android 后端出现媒体卡片。需要补原生桥接能力。

生命周期方面有可复用基础：MyGo 的 `MyGoActivity.kt` 明确让 Go 和窗口随进程存在，`onDestroy` 只 detach Activity；`HostImpl.kt` 有 `startHeadless(Context)`，音频也使用应用级 context。但这些基础不等于已经验证了后台播放、系统杀进程后的重建或任务移除行为。

## 建议实现路径

保留现有 Go 解码、队列和 AudioTrack 输出，增加 Kotlin 媒体桥接层，避免同时运行两个音频引擎：

```text
系统通知栏 / 锁屏 / 耳机按键
              ↕
MediaSessionService → MediaSession → SimpleBasePlayer 适配器
                                      ↕ 原生命令 / 状态事件
                              现有 Go Player
                                      ↓
                                PCM → AudioTrack
```

Media3 的 `SimpleBasePlayer` 是候选适配入口：`getState()` 提供完整状态快照，`handleSetPlayWhenReady`、`handleSeek` 等转发到 Go；Go 确认真实状态后回传并调用 `invalidateState()`。只声明实际支持的命令，遵守构造时 Looper 的线程要求，异步命令完成后再结束 Future。[6]

MyGo 原生插件机制支持 Kotlin 源文件、Gradle 依赖及 Manifest 的 application 条目，`PluginHost.emit` 可以将控制事件送回 Go。可先做项目内插件验证，再决定是否补进 MyGo 的 Android NowPlaying 后端。相关源码为 `plugins/location/mygo-plugin.json`、`internal/mobile/android/mygo/src/main/java/dev/mygo/Plugins.kt` 以及 `cmd/mygo/mobile_plugins_test.go`。

现有 Go Player 的入口和媒体回调依赖其 `post` 分发策略。接入时必须让服务拥有播放状态和命令分发的有效生命周期：Activity 不可见/重建时仍可响应命令，不能让回调依赖已销毁的窗口；冷启动恢复还需持久化队列/位置并明确用户触发的恢复策略。若服务无法通过受支持接口启动 Go，应先停下核对 MyGo 的能力边界，不能仅靠一条常驻通知宣称后台播放已完成。

另一条路径是 MediaSessionCompat + 手动 MediaStyle 通知和前台服务，但通知、通道、动作、状态及生命周期都需自行维护。当前建议优先验证 Media3 适配器。

## Manifest 与服务职责

项目里由 `internal/androidmedia/mygo-plugin.json` 合并进 Manifest，实际声明是：

```xml
<uses-permission android:name="android.permission.FOREGROUND_SERVICE" />
<uses-permission android:name="android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK" />
<uses-permission android:name="android.permission.POST_NOTIFICATIONS" />

<application>
    <service
        android:name="dev.mygo.MilkfrogePlaybackService"
        android:exported="false"
        android:stopWithTask="false"
        android:foregroundServiceType="mediaPlayback" />
</application>
```

服务在 `onCreate` 建立播放器适配器和 session，`onGetSession` 返回 session，在 `onDestroy` 释放 session、适配器和对应音频资源。若对外开放控制器，需按 controller 身份配置允许的命令。需要旧版浏览器/Android Auto 媒体浏览兼容时，按实际功能另加兼容接口，不默认宣称支持车载媒体库。[1]

从用户在前台点击播放等允许的入口启动/连接服务；不能假定任何后台时机都允许启动前台服务。Android 14+ 的 mediaPlayback 类型要求对应前台服务权限。[2]

音频焦点需和真实播放引擎配合：请求失败时不播放，失去焦点时暂停或按策略降音量，耳机断开时暂停；停止后释放焦点。目标 Android 15/API 35 及以上时，应用必须位于顶层或已运行前台服务才能请求音频焦点。使用自定义 AudioTrack 引擎时不能假定 ExoPlayer 已替我们处理这些事情。[3]

Android 13+ 的 `POST_NOTIFICATIONS` 权限对符合条件的媒体会话通知有豁免；前台服务仍必须带通知。普通通知的权限和通道应单独处理，不要为了播放先弹一个无条件阻塞的普通通知授权流程。[4]

## 真机验收范围

后续接入真实播放时，至少验证：前后台与锁屏连续播放；通知栏播放/暂停/切歌/定位双向同步；耳机按键与拔出；其他应用抢占焦点；Activity 重建；划掉最近任务；停止播放后的服务释放。进程被系统终止后的恢复需单独测试，不能与切到后台混为一谈。UI demo 的通过不覆盖这些项目。

## 官方资料

以下页面已读取核对，google.cn 为 Android 开发者文档官方域名：

1. [Background playback with a MediaSessionService](https://developer.android.google.cn/media/media3/session/background-playback?hl=en)
2. [Foreground service types · Media playback](https://developer.android.google.cn/develop/background-work/services/fgs/service-types?hl=en)
3. [Manage audio focus](https://developer.android.google.cn/media/optimize/audio-focus?hl=en)
4. [Notification runtime permission · Media sessions exemptions](https://developer.android.google.cn/develop/ui/views/notifications/notification-permission?hl=en)
5. [Media controls on mobile](https://developer.android.google.cn/media/implement/surfaces/mobile?hl=en)
6. [SimpleBasePlayer API](https://developer.android.google.cn/reference/androidx/media3/common/SimpleBasePlayer?hl=en)
