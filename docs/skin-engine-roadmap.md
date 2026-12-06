# 皮肤引擎路线（P0–P3）

A–F 已完成：令牌、样式集、场景、手机壳、去皮肤 id 都已落地，见 [skin-engine.md](skin-engine.md)。这份文档接着记下一程：把「一组页面样式」扩成一套设计语言运行时，让 Material、Liquid Glass 这类风格只改皮肤包就能成立。

## 现状（2026-12-06）

| 层 | 现状 | 位置 |
|---|---|---|
| 令牌 | 28 个令牌（20 色、2 个状态层透明度、5 个度量、Dark），`Apply` 写 25 个 `ui.Theme` 字段 | internal/skin/skin.go:14-55 |
| 样式 | 41 个 `Style` 槽、19 个 `Pages` 槽 | internal/skin/style.go:544-593、internal/skin/page.go:37-76 |
| 场景 | 14 个 `scene.Page`、52 个 `scene.Action` | internal/scene/scene.go |
| 外壳 | `skin.Shell` 管 232px 侧栏、84px 播放条、40px 顶栏、12px 页面间距与两扇窗口底色；`Pages.Desktop` 管桌面外壳的组合，app 只给侧栏、页面、顶栏、播放条与 Now Playing 的内容 | internal/skin/shell.go:6-60、internal/skin/page.go:45-76、internal/skin/classic/desktop.go:1-55、internal/app/ui_main.go:93-335 |
| 覆盖层 | `Style.Dialog / Popover / Toast` 归皮肤，app 只给开关与内容；手机 sheet 早前已迁 | internal/skin/style.go:510-541、internal/skin/classic/overlay.go |
| 行为 | `scene.Command` 带 pending / error，`scene.Receipt` 回执带 undo；`Like` 与 `PodcastHeader.Subscribe` 已改用它 | internal/scene/scene.go:165-184、internal/app/ui_scene.go:222 |
| 预画件 | 设置正文与 Now Playing 的歌词、舞台、墙都改由 scene 驱动；封面、墙背景与队列拖动状态仍是 `Env` 钩子 | internal/skin/style.go:59-142 |
| 设计语言 | 角色色、elevation、能力协商、`skin.Surface`、`skin.TypeScale`、`skin.Shape`、`skin.Motion`、`skin.Flow`、焦点环令牌与皮肤矩阵已落；皮肤可替换图标、改圆角/切角、动效、窄窗一列栅格与货架/栅格/列表流，可聚焦控件的命名与 Tab 路径有矩阵检查；classic 其余文本迁移未做 | internal/skin/skin.go:12-445、internal/skin/surface.go:10-126、internal/skin/type.go:1-109、internal/skin/shape.go:1-68、internal/skin/motion.go:1-52、internal/skin/layout.go:1-46、internal/app/ui_skin.go:43-75 |

结论：渲染层不缺能力，缺的是「设计语言运行时」的契约。MyGo 已经有 Material、玻璃、Effect、Animation、Router、Split、Sidebar、Tabs、Preferences，皮肤引擎还没把它们接进来。

## P0 —— 行为与令牌归位

目标：scene 携带完整状态，action 变成可等待的命令；令牌写满；app 不再替皮肤预画组件。

- [x] **scene.Command**：`Action` 升级为可回执的命令（pending / error / undo），`do` 返回结果，皮肤能显示提交中、失败与撤销。（2026-12-06，第二切片）

  第二切片新增 `scene.Command{Action, Pending, Error}` 与 `scene.Receipt{Action, Pending, Error, Undo}`；`Env.Do` 改为返回 Receipt。喜欢与播客订阅的按钮读命令状态：进行中变淡、失败改用 `Danger`，app 的 `liking` 计数与播客的 `subscribing` 填这两个字段。撤销只对喜欢与订阅返回反向动作；队列删除还没有恢复接口，先留空。
- [x] **headless Like**：新增 `scene.Like`、`scene.ToggleLike`、`skin.Style.Like`，删掉 `Env.Like / LikeProgram / TrackLike / PlayerLike / NowPlayingLike`；app 只组状态、发命令，classic 复刻心形与爆发动画。（2026-12-06，第一切片）

  第一切片把「喜欢」整个交给皮肤：scene 的 `Player`、`Track`、`Program`、`NowPlaying` 带 `Like{On, Enabled, Toggle}`；concept 上的心形、爆发、按下缩放由 `Style.Like` 画，app 只把 `scene.ToggleLike` 分派到 `toggleLikeID`。`likeOf` 不联网，列表在组场景前批量 `askProgramLikes`；手机歌词页的裸心形单独由 `phoneLikeHeart` 复刻，保留它原本没有爆发的样子。
- [x] **Tokens v2**：补语义角色（surface 层级、outline、inverse、scrim、状态层透明度、阴影），`Apply` 写满；可语义化的错误色改读 `Danger`，二维码、窗口交通灯与深色封面上的固定色保留常量。
- [x] **菜单与弹层内容**：`TrackMenu`、`NowPlayingMenu` 已迁到 `scene.Menu` + `Style.Menu`，设置正文已迁到 `scene.SettingsBody` + `Style.SettingsBody`（2026-12-06，第六切片）。

  第六切片把设置的 12 个分区变成数据：分组、行、控件种类（开关、下拉、分段、按钮、文本、皮肤选择器、可拖拽列表、账号卡、控件簇）、当前值与动作。app 只组 `scene.SettingsBody`，classic 画控件、皮肤选择器与歌词源拖拽；`SetSetting`、`PressSetting`、`SetSkin`、`MoveSetting` 让设置值、皮肤切换与排序都走 `do`。手机与桌面共用同一份正文，`Env.SettingsBody` 已删。
- [x] **进度条与音量**：`PlayerScrubber`、`PlayerVolume`、`NowPlayingScrubber`、`NowPlayingVolume` 已删，换成 `scene.Progress` + `scene.Volume` 与 `Style.Scrubber / PlayerVolume / NowPlayingVolume`（2026-12-06，第五切片）。

  进度值、下载比例、拖动状态与冒烟动画由 classic 自己持有；app 给 `scene.Progress{Position, Duration, Downloaded, HasDownloaded, Playing, Loading, Smoke, Levels}`。音量气泡的开关落在 `ui.Local`，滚轮、垂直滑杆与静音都发 `SetVolume` / `ToggleMute`；`Env.PaintsSurfaces` 让气泡在自绘皮肤上用令牌、在原生素材上用 AppKit 色。手机与灵动岛的旧 `scrubber` / `volumeSlider` 保留，等外壳迁移再收。
- [x] **Now Playing 内容件**：`NowPlayingLyrics`、`NowPlayingStage`、`NowPlayingWall` 改为 scene 数据 + Style，由皮肤决定排版。（2026-12-06，第七切片）

  第七切片把歌词、舞台、墙的内容都塞进 scene：`scene.Lyrics` 带 `Track` 与 `Quiet *HotComment`，`scene.Stage` 带 `Track`、`Light` 与同一份热评，`scene.Wall` 带 `Radio`。classic 自己持有歌词滚动与滑行（`skin.LyricsState`）、热评的淡入与上一条、骨架与广播条；app 只给歌词、位置、热评、灯色与电台，不再预画这四样。`Env` 删掉 `LyricsScroll / LyricsLag / LyricsQuiet / LyricsCard / LyricsReveal / LyricsSkeleton / StageLight / StageQuiet / StageCard / StageSkeleton / WallRadio`，留下封面、墙背景与队列拖动状态三个钩子。
- [x] **验收**：删掉一个 `Env` 预画闭包后，app 的调用点只少不多；`internal/app` 不出现皮肤 id；全量测试与帧对比通过。（2026-12-06，第七切片）

  第七切片一次删掉 11 个 `Env` 预画闭包（歌词 6 个、舞台 4 个、墙 1 个），app 侧只补场景字段与 `hotComment`；`internal/app` 仍未出现皮肤 id，grep 测试通过；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 全绿（app 126.677s），5 个帧测试 144 张与基线逐像素一致。

## P1 —— 外壳与覆盖层

目标：桌面外壳、集合页、覆盖层都归皮肤；app 只留窗口与路由。

- [x] **Shell 度量**：`skin.Shell` 管侧栏宽、顶栏高、播放条高、页面间距与窗口底色；app 只在 `shell()` 里合并默认值，播放条与经典页面读 `Env.Shell` / `Page.Gap`。（2026-12-06，第一切片）

  第一切片新增 `internal/skin/shell.go`：`SidebarWidth`、`PlayerHeight`、`PageGap`、`TopBarHeight`、`TopEdge`、`Window`、`SettingsWindow`，零值从 `DefaultShell()` 继承；`Skin.Shell` 与 `Env.Shell` 把它带到皮肤。app 删掉 `sidebarWidth`、`playerBarHeight`、`pageGap`、`topBarHeight`、`topEdgePad`、`buttonsHeight` 六个常量，主窗与设置窗的 `BackgroundColor` 改读 shell，切皮肤时用 `SetBackgroundColor` 同步。奶蛙的窗口底色改成奶油色 `light-dark(#faf6e9, #1f1c13)`，不再在窗口边缘露出系统灰。`Page.Gap` 让经典页面也读同一个间距。
- [x] **Shell 组合**：`Pages.Desktop` 接管桌面外壳的组合；侧栏、页面、顶栏、播放条与 Now Playing 由 app 提供内容，classic 决定摆放与覆盖时的省略。（2026-12-06，第二切片）

  第二切片新增 `skin.DesktopPage` 与 `Pages.Desktop`，`classic.desktop` 复刻原布局：侧栏宽度读 `Shell.SidebarWidth`，主区底色读 `Tokens.BG`、左侧 hairline 读 `Tokens.Hairline`；Now Playing 覆盖时跳过页面与两条 bar，只画覆盖层，保留原来不构建页面的性能行为。`MergePages` 与契约测试都覆盖新槽。窗口 chrome 与安全区留到 P1 的「窗口与平台差异」。
- [x] **集合页迁移**：Daily、Playlist、FM、Artist、Album 五页进 classic，13 个桌面页全部由 `Pages` 决定。（2026-12-06，第三切片）

  第三切片新增 `Pages.Daily / FM / Artist / Album / Playlist` 与对应 scene，经典实现落在 `internal/skin/classic/{daily,fm,artist,album,playlist}.go`。五页的页头、虚拟列表、专辑网格、播放/随机/收藏/更多菜单与 FM 心动卡都由皮肤画；app 只保留加载、分页、路由与 `PickArtistTab`、`PickFM`、`StartFM`、`TrashFM` 等动作。FM 播放态与空闲态、22 张桌面帧与基线逐像素一致，手机 23 张只剩已知的评论骨架 shimmer。
- [x] **覆盖层管理器**：dialog / menu / popover / sheet / toast 的皮肤契约；app 只提供内容 scene 与开关状态。（2026-12-06，第四切片）

  第四切片在 `Style` 增 `Dialog`、`Popover`、`Toast`：`skin.Dialog{Key, Open, Label, Width, Radius, Gap, Padding, Center, Content}` 与 `skin.Popover{Key, Open, Anchor, Label, Width, Content}` 只带开关与内容，`classic/overlay.go` 画遮罩、面板、阴影、圆角与进出动画；`Toast` 用 MyGo 的 `ToastViewportBase`/`ToastBase` 画整批 toast，时间与文本仍归 app。登录、歌单命名、删除歌单、版本提示四个对话框与账户菜单全部改走契约；`Style.Menu` 与 `Style.PhoneSheet` 保持原样。
- [x] **窗口与平台差异**：macOS 标题栏、Windows 边框、手机状态栏/导航栏安全区，用 capability 表达，不写死分支。（2026-12-06，第四切片）

  新增 `skin.PlatformTraits{SystemTitleBar, WindowButtons, TitleBarEdge, SafeArea, CommandKey}` 与 `Env.Traits`；app 只在 `ui_skin.go` 的 `traits()` 里把手机与 `runtime.GOOS` 翻成能力，布局改问 `SystemTitleBar` / `TitleBarEdge` / `WindowButtons` / `CommandKey`，`Env.SafeArea()` 在无安全区的平台返回零，classic 手机页照旧读它。窗口创建、托盘、系统媒体与刘海仍是平台集成，留在平台文件里。
- [x] **验收**：外壳只由皮肤包决定；换一个 shell 皮肤不改 `internal/app`。（2026-12-06，第四切片）

  `TestStyleMergesEveryPart` 覆盖三个新槽；`TestAccountMenu`、`TestAccountMenuOpensOwnPage`、`TestAutoCheckAsksAboutNewRelease`、`TestRemindLaterWaitsADay`、`TestCreatePlaylist`、`TestRenamePlaylist`、`TestDeletePlaylist`、`TestCancelDeletingPlaylist` 验证覆盖层交互未变；桌面 22 张逐字节一致，手机 23 张本次也逐字节一致（评论骨架 shimmer 的相位可能随时钟变化）；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过。

## P2 —— 设计语言运行面

目标：让一套设计语言能表达「材质、动效、排版、图标、导航」，而不是只换颜色。

- [x] **Material 角色**：primary / secondary / tertiary / container / on-* / surface tint / elevation，映射到通用令牌。（2026-12-06，第一切片）
- [x] **能力协商**：`Skin.Capabilities` 与 `fallback`，平台缺模糊、缺动态取色、缺某字体时退到声明好的下一档。（2026-12-06，第二切片）
- [x] **材质**：模糊、噪点、半透明、描边、内阴影作为可组合的 drawing primitive，不只给一个 `cardShade`。（2026-12-06，第三切片）

  第三切片新增 `skin.Surface` 与 `skin.Shadow`：`PaintMaterial` 组合 `glass.Blur`、填充与确定性 grain，`Apply` 组合边框、外阴影与内阴影；classic 的 `wall-frost` / `wall-foot` 改读 `Surface`。grain 按坐标哈希，不随帧移动；测试固定了墙帧的测试时钟，墙的 4 张帧与 HEAD 逐字节一致。
- [x] **排版与形状**：字体族/字重/字距/行高槽、图标集替换与圆角/切角已落（2026-12-06，第四、五切片）；classic 其余文本可继续迁移。
- [x] **动效**：页面转场、共享元素、按压/悬停曲线、减弱动效偏好。（2026-12-06，第六切片；共享元素沿用 Page 曲线，classic 尚无 Match 消费者，ReduceMotion 交给 MyGo）
- [x] **布局原语**：响应式断点与窄窗一列栅格已落（2026-12-06，第七切片）；`skin.Flow`/`skin.Arrangement` 把货架、栅格、列表做成显式选择，安全区沿用 P1 的 `Env.SafeArea`（2026-12-06，第十切片）。
- [x] **无障碍与平台**：`Tokens.Focus` 焦点环与 3:1 对比度检查已落（2026-12-06，第八切片）；每个皮肤的桌面主页、搜索、设置与手机主页都过了可聚焦控件有名字、Tab/Shift+Tab 能走动的矩阵检查（2026-12-06，第十切片）。
- [x] **一致性套件**：`TestSkinMatrixHome`、`TestSkinMatrixEdges`、`TestSkinMatrixCatalog`、`TestSkinMatrixPages`、`TestSkinMatrixPhoneRadio` 与 `TestSkinMatrixPhoneSettings` 已跑所有皮肤的主页、空搜索/长文本、六个目录页、榜单、日报、FM、播放列表、我的、设置窗口、手机电台与手机设置页（2026-12-06，第九、十切片）；`TestStyleMergesEveryPart` 补齐到 40 个非可选槽位，逐槽位契约与页面快照合并成一套（2026-12-06，第十一切片）。
- [x] **验收**：新增设计语言只改自己的包；缺能力时有降级而不是崩。（2026-12-06，第十一切片）

  `TestTokensOnlySkinFallsBackToClassic` 让一个只有 ID 与名字、没有部件/页面/外壳的皮肤仍拿到 classic 的完整框架；`TestNoSkinChecksInApp` 证明 app 不写皮肤 id；`TestAbilitiesFallBackThroughMaterials` 与 `TestAbilitiesTakeAccentAndFont` 证明缺模糊、缺动态色、缺字体时逐档回落；`TestStyleMergesEveryPart` 覆盖全部 40 个非可选部件（`Brand` 可选）。

## P3 —— 验收皮肤

目标：用两个极端风格证明引擎不是「奶蛙专用」。

- [ ] **Material 3 参考皮肤**：角色色、state layer、elevation、ripple、Filled/Outlined 按钮、NavigationBar。
- [ ] **Liquid Glass 参考皮肤**：玻璃材质、折射边缘、悬浮外壳、动态高光。
- [ ] **验收总则**：两个皮肤都只改皮肤包，`internal/app` 最多多一行 import；平台差异用 capability + fallback 表达，不把 Material 削成颜色；帧对比与全量测试通过。

## 进度记录

| 日期 | 阶段 | 变更 | 证据 |
|---|---|---|---|
| 2026-12-06 | P2 | 逐槽位契约补齐到 40 个非可选部件（`Menu`、`Scrubber`、`PlayerVolume`、`NowPlayingVolume`、`SettingsBody`、`PhoneSheet`），新增 `TestTokensOnlySkinFallsBackToClassic` 证明只有令牌的新皮肤仍拿到 classic 的部件、页面与外壳；P2 的一致性套件与验收完成 | `TestStyleMergesEveryPart`、`TestTokensOnlySkinFallsBackToClassic`、`TestNoSkinChecksInApp`、`TestAbilitiesFallBackThroughMaterials`、`TestAbilitiesTakeAccentAndFont` 通过；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 106.321s，skin 0.487s，classic 0.440s），`go build ./...` 与 `git diff --check` 通过 |
| 2026-12-06 | P2 | `skin.Flow`/`skin.Arrangement` 把栅格、货架、列表做成显式选择，`Env.Arrange` 负责折列与间距；classic 主页区块改走 `FlowGrid`；新增 `TestSkinMatrixAccessibility`、`TestSkinMatrixKeyboard`、`TestSkinMatrixPhoneAccessibility` 与 `TestSkinMatrixPhoneSettings`，检查可聚焦控件命名、Tab/Shift+Tab 路径与手机设置页 | `TestArrangeFlows` 与四个矩阵测试 `-count=5` 通过；桌面 22 张帧与 `/tmp/mf-focus-new` 逐字节一致；矩阵扩到 72 个组合；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 118.401s，skin 0.466s），`go build ./...` 与 `git diff --check` 通过 |
| 2026-12-06 | P2 | `TestSkinMatrixHome` 把注册表里的每个皮肤放到 1200/600 宽、明暗两种外观下画主页；`TestSkinMatrixEdges` 用长查询打开空搜索结果；`TestSkinMatrixCatalog` 再跑六个目录页的明暗两套；`TestSkinMatrixPages` 补榜单、日报、FM、播放列表、我的与设置窗口；`TestSkinMatrixPhoneRadio` 补手机电台；少于三种采样色的帧直接失败，`NM_FRAMES` 时存成 `matrix-*.png` | 矩阵测试通过，主页 8 + 空搜索/长文本 8 + 六个目录页 × 明暗 24 + 榜单/日报/FM/播放列表/我的/设置 24 + 手机电台 4，共 68 个组合；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 99.532s，skin 0.248s），`go build ./...` 通过 |
| 2026-12-06 | P2 | `Tokens.Focus` 成为独立焦点环颜色，透明时回落 `Muted`；`Apply` 写 `Theme.Focus`，不改 `Tint` 的平台焦点；`TestSkinFocusRingIsVisible` 检查宽度与对页面/Sheet 的对比度 | `TestFocusFallsBackToMuted`、`TestSkinFocusRingIsVisible` 通过；焦点令牌接入后 71 张帧与 HEAD 逐像素一致；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 105.595s，skin 0.257s），`go build ./...` 通过 |
| 2026-12-06 | P2 | `skin.Shape{Radius, Cut}` 落进皮肤契约；Radius 替换部件圆角，Cut 用短边比例画直切角，零值仍走 FillRadii；classic 的手机 section 胶囊与播放盘改走 shapeBox | `TestShapeChamfersCorners`、`TestShapeRadiusFallbacks` 通过；零 Shape 重渲染 71 张帧与 HEAD 逐像素一致；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 119.456s，skin 0.572s），`go build ./...` 通过 |
| 2026-12-06 | P2 | `skin.Page.Narrow` 让页面知道只剩一列，`Env.Columns` 在窄页固定返回 1，app 的 `columns` 同一规则；窄窗断点按扣掉侧栏与 padding 后的内容宽度算，货架/列表的显式切换仍待做 | `TestColumnsFoldsWhenNarrow`、`TestNarrowWindowFoldsToAColumn` 通过；1200×800 下 Narrow 为 false，71 张帧与 HEAD 逐像素一致；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 113.089s，skin 0.341s），`go build ./...` 通过 |
| 2026-12-06 | P2 | `skin.Motion` 用 nil 表示沿用 classic、设置则替换；classic 的导航/播放键/卡片/单曲行悬停与按压、dialog/popover、手机设置页转场接入，`Page` 兼作共享元素曲线，ReduceMotion 仍由 MyGo 处理 | `TestMotionFallsBack` 通过；动效接入后 71 张帧与 HEAD 逐像素一致；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 131.873s，skin 1.067s），`go build ./...` 通过 |
| 2026-12-06 | P2 | `skin.TypeScale` 与 `skin.TextStyle` 落进皮肤契约，classic 的 heading/section/card/track 改读角色；`Skin.Icons` 让皮肤替换任意 SVG；修正 phone native 强调色只写 legacy、被角色覆盖的问题 | `TestTextStyleFillsFallback`、`TestTypeScaleAppliesFamily`、`TestTypeScaleRole`、`TestSkinIconsOverrideAndFallBack`、`TestPhoneNativeKeepsPlatformAccent` 通过；桌面 48 张帧与 HEAD 逐像素一致，手机 23 张只有 `phone-np-comments` 的骨架 shimmer 相位差；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 110.622s，skin 0.563s），`go build ./...` 通过 |
| 2026-12-06 | P2 | `skin.Surface` 把模糊、填充、确定性 grain、描边、外阴影与内阴影组合成 drawing primitive；`Apply` 把元素拥有的部分挂上去，classic 的墙霜层/底栏改读它 | `TestSurfacePaintsFillAndBorder`、`TestSurfaceDrawsGrain` 通过；`TestWallFrames` 固定测试时钟后连续 3 次运行，4 张帧的 md5 均保持不变，且与 HEAD 的 `glass.Blur` 版本逐字节一致；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 98.180s，skin 0.506s），`go build ./...` 通过 |
| 2026-12-06 | P2 | `skin.Capabilities` 声明材质链、动态强调色与字体偏好，`Skin.Abilities` 对 `PlatformCapabilities` 取第一个可用项；app 从 `Preferences`/`Vibrancy` 推出材质、从系统取强调色、按需读字体，挂到 `Env.Abilities` | `TestAbilitiesFallBackThroughMaterials`、`TestAbilitiesTakeAccentAndFont` 通过；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 102.547s）；`go build ./...` 通过 |
| 2026-12-06 | P2 | `skin.Roles` 26 个 Material 角色与 `Tokens.Elevation` 落进令牌；`Tokens.Resolve` 让角色与 legacy 字段双向补齐，`SurfaceAt` 按级数调 surface tint；classic 不改，native/milk 解析后值不变 | `TestRolesResolveFromLegacy`、`TestRolesFillLegacyTokens`、`TestRoleOverridesLegacyAlias`、`TestSurfaceElevationTints` 通过；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 99.941s，skin 0.645s） |
| 2026-12-06 | P1 | `Style.Dialog / Popover / Toast` 接管覆盖层；`skin.PlatformTraits` + `Env.Traits` 接管标题栏、窗口按钮、顶栏边缘、安全区与快捷键键位；四个对话框与账户菜单改走皮肤，app 的布局不再直接问 `runtime.GOOS` | `TestStyleMergesEveryPart`、`TestAccountMenu*`、`TestAutoCheckAsksAboutNewRelease`、`TestRemindLaterWaitsADay`、`TestCreatePlaylist`、`TestRenamePlaylist`、`TestDeletePlaylist`、`TestCancelDeletingPlaylist` 通过；桌面 22 张逐字节一致，手机 23 张本次也逐字节一致（评论骨架 shimmer 的相位可能随时钟变化）；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 95.481s） |
| 2026-12-06 | P1 | `Pages.Daily / FM / Artist / Album / Playlist` 接管五个集合页；五页的页头、虚拟列表、网格、播放/随机/收藏/更多与 FM 心动卡进 classic；修正 FM 空闲渐变与封面过渡 key；`PickArtistTab` 不再重置列表滚动 | `TestPagesMergeEveryPage`、`TestFMDesktopModes`、`TestDesktopMilkFrames`、`TestPhoneFrames` 通过；本批 22 张桌面帧逐字节一致；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 98.822s） |
| 2026-12-06 | P1 | `Pages.Desktop` 接管桌面外壳组合，`classic.desktop` 摆侧栏/页面/顶栏/播放条/Now Playing；覆盖时跳过页面与 bars | `TestPagesMergeEveryPage`、`TestDesktopTheme*`、`TestOwnPageFrames`、`TestCatalogFrames` 通过；`go build ./...` 通过；167 张帧与 `7d36de4` 逐像素一致（compared 167 different 0） |
| 2026-12-06 | P1 | `skin.Shell` 接管侧栏/顶栏/播放条/页面间距与窗口底色；删 app 六个布局常量，播放条与经典页面读 `Env.Shell` / `Page.Gap`；奶蛙窗口底色改奶油色，切皮肤同步 `SetBackgroundColor` | `TestSkin*`、`TestShellMergesEverySize`、`TestStyleMergesEveryPart`、`TestPagesMergeEveryPage`、`TestDesktopThemeSelection`、`TestDesktopThemeAppearance`、`TestOwnPageFrames`、`TestCatalogFrames` 通过；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 131.278s）；`-run 'Frames'` 的 167 张帧与 `7d36de4` 逐像素一致（compared 167 different 0） |
| 2026-12-06 | P0 | `scene.Lyrics`、`scene.Stage`、`scene.Wall` 带歌词、热评、灯色与电台；`skin.LyricsState` 管滚动与滑行，classic 画热评卡、骨架与广播条；删 11 个 Env 预画钩子 | `Test.*Lyric|Quiet|Stage|Wall|NowPlaying|Phone` 通过（app 91.694s）；5 个帧测试 144 张与基线逐像素一致（compared 144 different 0）；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 126.677s） |
| 2026-12-06 | P0 | `scene.SettingsBody` + `Style.SettingsBody`，12 个设置分区改成数据；新增 `SetSetting`、`PressSetting`、`SetSkin`、`MoveSetting`，classic 画开关/下拉/分段/按钮/皮肤选择器/歌词源拖拽 | `TestChooseIslandFontDownloads`、`TestLyricSourcesSettingsInteractions`、`TestLyricSourcesSettingsRefreshCurrent`、`TestNowPlayingSourcePinnedAndReselected`、`TestSettingsSwitchSaves`（开关点击要落在控件上，且 headless 里原生主题源要置空）；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 109.968s）；5 个帧测试 144 张与基线逐像素一致（compared 144 different 0） |
| 2026-12-06 | P0 | `scene.Progress` + `scene.Volume` + `Style.Scrubber / PlayerVolume / NowPlayingVolume`，删四个 Env 钩子；播放条/舞台/墙/Now Playing 的进度与音量由 classic 画，气泡开关进 `ui.Local` | `Test.*Volume|Test.*Scrub|Test.*Seek|TestPlayer|TestNowPlaying|TestStage|TestWall|TestPhone`；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 105.290s）；144 张帧与基线逐像素一致（compared 144 different 0） |
| 2026-12-06 | P0 | `scene.Menu` + `MenuItem` + `Style.Menu`，单曲/队列/Now Playing/舞台/墙的三点菜单改由 classic 画；`CopyText`、`PlayNext`、新建/添加/移除歌单动作进 `do` | `TestSongMenu`、`TestPlaylist`、`TestQueue`、`TestMenu`；5 个帧测试 144 张与基线 `bedf832` 逐像素一致（compared 144 different 0） |
| 2026-12-06 | P0 | `scene.Command` + `scene.Receipt`，喜欢/订阅显示提交中与失败，`do` 回执带撤销动作 | `TestLikeCommandCarriesItsState`；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 119.915s）；17 个视觉测试 144 张帧与基线 `bedf832` 逐像素一致 |
| 2026-12-06 | P0 | `scene.Like` + `ToggleLike` + `Style.Like`，删五个 Env like 钩子 | `TestLikeFromPlayerBar`、`TestLikeEpisode`、`TestLikeEpisodeRow`、`TestPhoneListLikeWithoutHover`；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过；102 张帧中 wall 与基线逐字节一致，stage 帧本身随时钟抖动（基线自比也不同），phone-np-comments 为已知骨架相位 |