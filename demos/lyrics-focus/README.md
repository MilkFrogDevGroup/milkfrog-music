# Milkfroge Music · 独立 UI demo

使用项目锁定的 MyGo 版本，独立入口、独立应用标识。所有界面改动仅在本目录；只读取主程序的歌词数据类型和分词工具，没有改动主播放器。

## 页面与操作

启动进入歌词专注页，顶部可切换 **封面 / 歌词**，点击大封面也能进入歌词。收起播放页或点击歌手名进入浏览页，顶部可切换 **歌手 / 专辑**；点击底部歌曲信息打开封面播放页。

- **流动背景**：封面色相直方图提取主色，四个半透明光球沿不同轨迹移动。启动时对光球做一次可分离高斯模糊，运行时复用贴图；不再每帧对整屏做模糊。使用 Painter 的 60 fps 独立重绘，慢帧保留实际经过的时间。暂停、离开歌词页、窗口失活或开启减少动态效果时冻结背景，恢复时不跳过暂停的时间。
- **逐词 / 逐字歌词**：参考主程序 `ui_nowplaying.go` 的词时间模型及 `internal/island` 的字形遮罩。英文按词、日文按字，依据各自 Start / End 时间在字形内部连续扫亮，带柔和边缘。按 UTF-16 范围取排版后的几何，换行的词继续使用同一进度；只重绘，不随每一帧重新排版。暂停冻结、松开进度条定位、点击歌词跳句，都会立即更新亮度。翻译、可用时的罗马音开关继续保留。
- **歌手 / 专辑页**：68 DIP 歌手头像、76 DIP 专辑图，信息左图右文；简介默认短文，点展开查看更多并可收起。关注按钮跟在歌手信息里。歌曲行左右 12 DIP 边距、无序号；播放是唯一高亮主操作。底部固定当前播放条，歌曲信息旁仅保留队列和播放 / 暂停，点击队列打开可拖动的播放队列。队列保留播放来源，切换浏览页面不会改变队列。
- **封面播放页**：封面靠近顶部，标题 24 DIP、歌手 16 DIP，进度轨道 3 DIP 并常显进度点，下方显示已播放和总时长。底部按「模式 / 上一首 / 大播放按钮 / 下一首 / 队列」排列；封面背景增加暗色遮罩保证文字可读。小屏缩小封面，给信息与控制留出空间。
- **播放控制**：歌词页左侧为上一首、播放 / 暂停、下一首，右侧为模式、可用时的罗马音、翻译。点击模式在列表循环、随机、单曲循环之间切换；模拟播放结束时遵守模式。手动下一首可离开单曲循环，随机播放后上一首可返回历史歌曲。
- **添加到歌单**：封面标题右侧的加号打开底部抽屉。支持同时加入多个演示歌单，选中后显示勾号和「已添加」，再次点击取消；按歌曲分别记忆当前进程内的选择。「已赞的歌曲」与歌词页喜欢状态同步。抽屉可下拉、点击外部或返回键关闭。
- **字体**：Android 使用设备自带的 Noto Sans CJK，避免 OEM 手写主题影响排版，不修改系统设置；其他平台回退系统 sans-serif。

**这是交互与视觉 demo，没有音频、网络或持久化关注；Android 媒体服务展示的是同一个模拟播放时钟。** 所有逐词时间都是 `SpreadWords` 产生的模拟数据，不是正式 YRC 资源。目录曲目与 Love Story 进入歌词页后显示明确标注的原创演示歌词，不是对应歌曲的真实歌词。Fearless 封面、头像及部分低分辨率封面裁自用户提供的参考截图，目录专辑图和列表图片为布局占位，不代表真实专辑封面。

## 真机运行

本机环境：Go 1.27.3、JDK 17、Android SDK 36、NDK 27.2.12479018。Android 工具和缓存位于 `/mnt/data/Linux/android-dev`。本机专用 Gradle 配置优先使用阿里云镜像，没有改动项目或 MyGo 源码的仓库配置。

```bash
source /mnt/data/Linux/android-dev/env.sh
cd /mnt/data/Linux/github/rookie-music/demos/lyrics-focus
go tool mygo dev -platform android -device 3B6F5AE910B6X8M6
```

使用已连接的手机与 scrcpy。开发包名仍为 `com.rookie.lyricsfocus.dev`，保留原有安装槽位；产品名使用 Milkfroge Music。桌面可在本目录执行 `go run .`。

## 验证

从项目根目录执行：

```bash
CGO_ENABLED=0 go test ./demos/lyrics-focus -count=5
go tool mygo vet ./demos/lyrics-focus
NM_FRAMES=/mnt/data/Linux/android-dev/frames CGO_ENABLED=0 go test ./demos/lyrics-focus -run TestFrames
```

交互测试覆盖进度松手定位、暂停与切歌、语言开关、关注、展开 / 收起、专辑导航、歌曲选择、队列来源、播放模式、上一首历史、封面导航及逐曲歌单多选。时钟测试使用固定时间，验证慢帧、暂停恢复及单词时间边界。`perf_test.go` 验证背景在软件渲染下仍请求连续帧，以及暂停 / 浏览页面空闲时停止重建。视觉测试输出英文、日文、折叠 / 展开歌手页、专辑页 PNG，需人工查看。

## Android 系统播放控制

`mediasession/` 是仅供 demo 导入的 MyGo 原生插件。通过 Android 框架的 `MediaSession`、`PlaybackState`、`MediaMetadata` 和 `Notification.MediaStyle` 注册系统媒体控制，使用 `mediaPlayback` 前台服务维持模拟时钟。没有手绘通知、悬浮窗权限或 MyGo 补丁，也没有新增 Maven 依赖。

- 系统卡片提供封面、歌曲、歌手、总时长、自动前进的进度，以及上一首 / 播放暂停 / 下一首；接入系统进度拖动回调。点击卡片返回 demo。
- App 内操作发布新的状态快照，系统操作回调同一个 demo 模型；后台曲终仍遵守列表循环 / 随机 / 单曲循环。状态改变时才同步，不逐帧重发通知；系统按单调时钟推进进度。
- 播放时服务保持前台，暂停时退出前台并保留可恢复的媒体通知；停止 / 移除通知释放媒体会话。播放中划掉最近任务保留服务，暂停时划掉会清理。强行停止或进程死亡后不自动恢复，不宣称具备正式播放器的恢复能力。
- 通知标有「UI Demo · 无音频」。因为没有音频引擎，不请求音频焦点；真实播放接入还需要音频输出、焦点及耳机拔出处理。服务不对外导出。
- 卡片属于 Android 的统一媒体控件。一加实机顶部「流体云」还有系统包名白名单限制，demo 尚未显示这个胶囊；详见 [实机调查](android-system-media.md)。应用不创建额外的覆盖浮窗。符合条件的媒体会话通知使用系统通知权限豁免；启动 demo 不请求普通通知权限，只有手动开启下述 Live Updates 实验时才请求。

真机检查：在 demo 点击播放后下拉系统控制中心；用系统按钮暂停 / 恢复 / 切歌，拖动进度后返回歌词页核对位置。在后台让歌曲结束，检查模式和下一首。暂停后清除卡片，再回到 demo 播放，检查会话重新建立。

`media_test.go` 使用固定时钟覆盖系统命令、暂停恢复、seek 边界、过期事件和后台曲终模式；Android 服务、通知样式和进度交互需在真机验证。


## Android 官方 Live Updates 实验

封面播放页右上角的胶囊图标打开系统实时通知测试面板。它显示版本、通知权限、
允许提升状态、通知结构资格以及系统实际设置的 `FLAG_PROMOTED_ONGOING`；
「请求提升」与「实际已提升」分别判断。通知设置按钮打开系统应用通知设置。

- 这是显式开启的 `Notification.ProgressStyle` 实验；现有 MediaSession / MediaStyle
  媒体控制继续保留。只有点击「开始测试」才申请 `POST_NOTIFICATIONS`。
  Manifest 同时声明非运行时权限 `POST_PROMOTED_NOTIFICATIONS`。
- 使用官方公开的 `android.requestPromotedOngoing` extra 请求提升，以便仍使用 SDK 36
  编译；运行时检查 `SDK_INT_FULL >= 3600001`（36.1）。API 36.1 之前的系统只显示
  版本说明，不发测试通知，不申请额外权限，也不创建覆盖浮窗。
- 测试通知展示明确标注的 UI demo 模拟播放进度，每 5 秒更新；暂停即移除，恢复
  播放后重建，切歌 / seek 立即更新。可在通知上暂停、切下一首或结束测试。
  结束测试、服务销毁会清理通知和定时器；测试开关不跨进程恢复。
- `canPostPromotedNotifications()`、`hasPromotableCharacteristics()` 和实际发布通知
  的标志用于诊断。它们不能替代实机对状态栏 chip 的视觉验收；OEM 还可能加条件。
- 当前 Android 15 一加设备只能验收版本回退；需要 36.1 或更新系统验收提升路径。
  Android 官方没有把 `MediaStyle` 列入可提升样式，也没有承诺普通音乐播放场景
  可提升。此入口是兼容性实验，未宣称获得音乐胶囊资格。

本实现仅增加 demo 的 Go/Kotlin 桥接代码，未引入 OPPO SDK、新 Maven 依赖或修改 MyGo。
参考：[Live Updates](https://developer.android.com/develop/ui/views/notifications/live-update)、
[ProgressStyle](https://developer.android.com/reference/android/app/Notification.ProgressStyle)、
[完整版本常量](https://developer.android.com/reference/android/os/Build.VERSION_CODES_FULL)。


本次验证（2026-11-23）：demo 测试以 `-count=5` 通过，`go tool mygo vet` 通过；
Android debug APK 编译、安装到现有手机成功，已看到封面页新入口，已确认安装包
声明两项通知权限。手机随后在使用其他应用，未继续触屏验收版本说明弹窗；
36.1 上的发布、权限拒绝、进度更新、通知按钮与实际提升仍待支持版本的实机验证。

## 首页、设置与主题

启动 demo 现在先进入首页。顺序为每日推荐 → 我创建的歌单（我喜欢在首位）→
收藏的歌单 → 更多推荐。卡片打开各自的演示歌单，歌曲可驱动同一个模拟播放器；
「我喜欢」根据播放器的爱心状态即时生成。首页下方可进入歌手/专辑页，右上角进入设置。
底部仍只保留队列和播放/暂停，收起播放器返回此前浏览页面。

三幅奶蛙画作取自用户提供的奶蛙博物馆，随包离线使用，压缩后共约 500 KiB；
来源见 [assets/ARTWORKS.md](assets/ARTWORKS.md)。歌单内容是本地演示数据。

设置改为紧凑分组：外观、音源与工具、歌词来源、播放。支持来源开关与优先级移动。
奶蛙浅色/深色使用奶油黄、暖棕、少量苔绿；系统取色从 Android 12+ 的公开
`system_accent*` / `system_neutral*` 资源构造 MD3 语义配色，并跟随系统深浅模式。
回到前台和进入设置时重新读取。桌面及旧系统使用明确标注的 MD3 备用方案。
浏览页面共用语义颜色，播放页继续从专辑封面取色。设置选项仅存于本次 demo 会话。

## Android 应用内补源安装

设置 → 补源工具提供国内镜像/上游直连、下载进度、取消、失败重试、运行版本检测。
这是 demo 独立安装器；不调用仅支持 Windows 的正式安装器，也不接入正式音频引擎。
仅支持 ARM64 Android。安装后不代表能访问 YouTube，也不改变真实播放链路。

Android 禁止从应用可写目录直接执行下载的程序。`toolruntime/` 通过原生模块随包携带
四个小型启动程序（Python、FFmpeg、ffprobe、QuickJS），由系统解包到 `nativeLibraryDir`；
大型运行资源下载到应用私有目录。无需 Termux，不运行桌面版二进制。

- 固定资源版本：Maven Central 的 `io.github.junkfood02.youtubedl-android` 0.18.1。
- 国内来源：阿里云 Maven Central 镜像，两个完整归档均已与上游核验 SHA-256。
  安装时也使用代码内固定的 SHA-256 校验，不以镜像提供的校验值自证。
- 下载两个多 ABI AAR 共 198,584,554 字节（189.4 MiB），只保留 ARM64 的 Python、
  FFmpeg 运行资源和 yt-dlp；下载包逐个删除。预留约 350 MiB 空闲空间较稳妥。
- 先在私有临时目录下载、校验、受限解包，再实际运行五个工具检测；全部通过才发布。
  拒绝路径越界、链接越界、重复条目、异常展开大小。失败/取消保留上次安装。
  中断的目录切换在下次启动恢复。版本信息和文件占用由实际安装结果提供。
- 四个启动程序原始大小共 1,471,272 字节，在当前 APK 内压缩约 690 KiB。
  许可和源码入口随 APK 放在 `TOOL-NOTICES.txt` 与 `TOOL-LICENSE-GPL-3.0.txt`。

### 构建工具版本

项目 Go 依赖保持原样。锁定版本的 MyGo CLI 不支持 `android.extractNativeLibs`，
此 demo 的 Android 打包必须使用本地 MyGo 仓库 `400ba3b` 或后续支持该选项的 CLI：

```bash
# 本机已构建 /mnt/data/Linux/android-dev/mygo-demo
source /mnt/data/Linux/android-dev/env.sh
cd /mnt/data/Linux/github/rookie-music/demos/lyrics-focus
/mnt/data/Linux/android-dev/mygo-demo dev -platform android -device 3B6F5AE910B6X8M6
```

从 MyGo 源码构建 CLI 的命令为 `go build -o /path/to/mygo-demo ./cmd/mygo`。
不要用旧 CLI 打包此 demo 后声称工具可运行；必须检查 APK 合并 manifest 的
`android:extractNativeLibs="true"`。原生模块构建任务自动获取并校验归档，缓存于
Gradle 用户目录的 `milkfroge-tools/`，不会把整个 AAR 放进 APK。


### 本次真机验收（2026-11-23）

在已连接的 Android 15 ARM64 一加手机上，通过 demo 内的「国内镜像」完成整个在线安装。
安装后五个运行检测均通过；重新构建并启动后，也通过实际运行检测恢复「已就绪」状态。
实测版本为 Python 3.12.11、yt-dlp 2025.11.12、FFmpeg / ffprobe 7.1.1，QuickJS 执行
`console.log` 成功。此处是固定工具包的实际版本，不代表各项目最新版本。

工具文件合计约 121.7 MiB，文件系统分配约 124.7 MiB；完整 debug APK 为
14,379,219 字节（约 13.7 MiB），包含工具许可文件。APK 使用压缩并解包原生库的打包方式，
因此不能与旧打包方式直接比较大小来计算新增功能开销；四个工具启动程序的压缩体积仍约 690 KiB。

已在手机上检查首页、设置、安装结果及系统取色。系统取色读取到了手机当前的深色棕橙配色，
界面及状态栏图标随主题切换。三幅作品用于首页推荐和歌单封面。
`CGO_ENABLED=0 go test ./demos/lyrics-focus/... -count=5`、
`go tool mygo vet ./demos/lyrics-focus` 均通过；最终页面另以 `NM_FRAMES` 渲染检查。
