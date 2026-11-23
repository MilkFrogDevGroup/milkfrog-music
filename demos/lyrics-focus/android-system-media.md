# Android 系统媒体卡片与一加流体云调查

调查日期：2026-11-23。实机：一加 PKG110，Android 15，Oplus ROM V15.0.2。
以下厂商行为仅针对这台手机的软件版本。

## 结论

通知中心/控制中心的系统媒体卡片和状态栏顶部的音乐胶囊是两个入口。
前者通过 Android `MediaSession`、`PlaybackState`、`MediaMetadata` 和
`Notification.MediaStyle` 接入；后者在这台手机上由 Oplus 系统媒体组件生成，
还受系统包名白名单和显示状态控制。

离开应用时看到的封面与波形胶囊属于「流体云」，不是应用自行绘制的悬浮窗。
接入标准媒体会话是基础，但无法据此保证任何应用都能出现在这个顶部入口。

## 实机证据

1. 系统组件 `com.oplus.mediacontroller`（15.001.005）通过
   `SlMediaService` 接收系统媒体数据。它已读取过 demo 的封面；网易云播放时，
   SystemUI 诊断记录显示状态栏条目的 `pkg=com.netease.cloudmusic`、
   `hostPackage=com.oplus.mediacontroller`、`shouldShow=true`。
2. 从手机只读提取的 `/system_ext/priv-app/SystemUI/SystemUI.apk` 中，
   `assets/app_systemui_oplus_media_controller_config.xml` 内置白名单有 68 个包名，
   配置版本字段为 `20250213`，其中包含：

   ```xml
   <packageName name="com.netease.cloudmusic"/>
   <packageName name="com.spotify.music"/>
   ```

   demo 的 `com.rookie.lyricsfocus.dev` 不在这份内置名单中。
   这份文件是出厂默认配置，不等于已经读取到了当前运行时的完整名单。
3. SystemUI 的 `OplusMediaRusUpdateManager` 读取上述内置文件，并支持
   `app_systemui_oplus_media_controller_config` 的厂商 ROM 配置更新及缓存。
   系统将名单通过 `setWhiteList` 传给媒体组件。
4. 媒体组件创建状态栏卡片时检查播放状态、状态栏显示开关及名单是否包含
   当前媒体包名；后续更新同样执行包名检查。因此这不是仅凭标准
   `MediaSession` 就能强制开启的入口。
5. `SlMediaService` 受 `android.permission.LAUNCH_OPLUS_MEDIA_CONTROLLER`
   保护，保护等级为 `signature|privileged`。普通应用不能通过直接绑定该系统
   服务、调用其名单接口来让自己加入名单。

以上来源是这台实机的诊断信息与系统 APK 静态检查，并不是厂商公开接入合同。
没有修改系统名单、替换包名、申请悬浮窗权限或改动网易云。
已找到通用流体云的官方接入流程和音乐模板；但音乐胶囊名单的具体申请规则、
通用接入是否会授予系统音乐胶囊资格，公开文档尚未明确，仍需向厂商确认。
网易云和 Spotify 出现在名单中，也不能证明它们一定集成了额外的厂商 SDK。

## demo 的接入与验证范围

- Android 原生桥接代码位于 `mediasession/`，仅 demo 导入；使用前台
  `mediaPlayback` 服务保有媒体会话。
- 在实机控制中心已看到 demo 的系统媒体卡片，包含歌曲、歌手、封面及播放控制。
- 已观察到 demo 在界面不显示时通过原生结束回调切到下一首，并更新系统媒体信息。
- Go 回调的播放、暂停、切歌、进度边界与过期事件处理有确定性测试；
  系统进度拖动已接入，但未完成实机拖动验收。
- demo 仍是模拟播放时钟，没有音频输出或音频焦点；耳机按键的系统路由未验收。
- demo 的顶部流体云胶囊尚未出现，暂不宣称实现。白名单限制需要厂商支持；
  即便未来获准进入名单，真实播放状态、前后台切换等触发条件也仍需实机验证。

## 官方申请与开发入口

2026-11-23 查阅的 OPPO 官方文档提供了以下路径：

- [流体云快速开始](https://open.oppomobile.com/documentation/page/info?id=12639)：
  完成开发者认证，联系 OPPO 申请授权码、意图和服务 ID；提供服务名称、URL、
  APK 包名、应用名称及说明使用场景的 PRD。文档要求厂商分配意图和策略。
- [SeedlingSupportSDK 接入指南](https://open.oppomobile.com/documentation/page/info?id=12719)：
  申请服务、开发 UPK 卡片、接入 SDK 数据。页面展示 3.0.7，不据此断言它是最新版本。
- [流体云模板 / 音乐模板](https://open.oppomobile.com/documentation/page/info?id=12658)：
  官方确有 `<card-template entry="notification" category="media">` 音乐模板，
  提供封面、进度、上一首、播放暂停、下一首等区域；示例由
  `com.oplus.mediacontroller.SlMediaCardProvider` 处理媒体控制，和实机组件一致。
- [官方联系我们](https://open.oppomobile.com/documentation/page/info?id=11738)：
  页面提供在线客服入口，可进一步询问第三方音乐应用的媒体胶囊准入流程。

SDK 侧的注册信息包括 Manifest 元数据 `com.oplus.ocs.card.AUTH_CODE`、
`SeedlingCardWidgetProvider`、`com.oplus.seedling.action.SEEDLING_CARD`，以及
配置中的服务 ID。文档通过 `SeedlingTool.updateIntelligentData(...)` 等接口触发
场景，事件与意图需由厂商分配。这些是通用流体云接入能力，不能直接等同于
「调用一个公开方法就能将任意音乐包名加入系统名单」。

以上是入口调查，没有提交申请、联系厂商或在 demo 集成未获得授权的厂商 SDK。

## 原生 Android 的 Live Updates / 状态栏胶囊

[Android 官方 Live Updates 指南](https://developer.android.com/develop/ui/views/notifications/live-update)
确认原生系统具有状态栏 chip，并可将符合条件的持续通知提升到更显眼的位置。
它通过应用本地通知接口请求提升，官方流程没有要求先申请厂商开发者服务 ID。
请求不保证展示，系统资格检查、用户设置和 OEM 条件仍然有效。

接入涉及持续通知、标题、`POST_PROMOTED_NOTIFICATIONS`、
`setRequestPromotedOngoing(...)` 以及 `canPostPromotedNotifications()`。
版本必须分别检查：官方参考页中 `canPostPromotedNotifications()`、
`hasPromotableCharacteristics()` 和 `setShortCriticalText(...)` 标注为 API 36；
framework 的 `setRequestPromotedOngoing(...)`、请求 extra 与
`POST_PROMOTED_NOTIFICATIONS` 标注为 **36.1**，不能只判断 SDK >= 36 就直接调用。
AndroidX Compat 接口的可用版本还需按实际依赖核对。

当前指南允许 standard、BigTextStyle、CallStyle、ProgressStyle、MetricStyle，
**没有列出 MediaStyle**。使用场景要求用户主动发起、正在进行且具有时效性；
示例包括导航、打车、配送等。因此现有音乐媒体通知不能仅加一个标记就承诺获得
原生胶囊，也不应把音乐伪装成配送或导航。文档没有明确说明所有音乐场景都被禁止，
但尚不能把它视为音乐胶囊的通用替代方案。

参考 API：

- [Notification.Builder](https://developer.android.com/reference/android/app/Notification.Builder)
- [NotificationManager](https://developer.android.com/reference/android/app/NotificationManager)
- [Manifest.permission](https://developer.android.com/reference/android/Manifest.permission)

## 后续接入方向

继续保留标准媒体会话，正式播放器接入真实音频后补全音频焦点、拔耳机处理和
后台生命周期。当前实机为 Android 15，不能直接使用上述 Android 36/36.1 平台能力；
顶部音乐胶囊应向 OPPO 确认音乐应用接入和名单资格，获得支持后再验收。
这属于系统与厂商接入条件，现有调查未发现需要通过修改 MyGo 解决的问题。

Android 标准媒体接口本身不提供修改 Oplus 白名单的能力。系统媒体卡片参考
[官方媒体界面指南](https://developer.android.com/media/implement/surfaces/mobile)。


## demo 的官方 Live Updates 实验实现

封面页右上角提供独立的 opt-in 测试入口，代码位于
`mediasession/android/LyricsDemoLiveUpdates.kt`。保留 MediaStyle 媒体通知，另用
ProgressStyle 展示模拟进度。声明所需权限，使用公开 promotion extra，运行时
门限为 36.1；不支持的系统只显示说明，不伪造悬浮胶囊。

测试面板读取通知权限、允许提升、结构资格和已发布通知的实际提升标记。
只在测试启用且播放中以 5 秒周期更新，暂停、结束测试和服务销毁会清理。
这实现了官方接口的请求和诊断链路；当前 Android 15 设备无法验收提升路径，
不能据此声称顶部胶囊已出现，音乐场景的系统准入限制仍然有效。
