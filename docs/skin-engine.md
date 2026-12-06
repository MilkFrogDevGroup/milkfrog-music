# 皮肤引擎（开发路线）

把皮肤从「一个布尔值 + 一块色板」改成「令牌 + 样式集 + 布局」，让布局、组件样式、颜色都归皮肤；应用退出一切皮肤判断。本文是执行路线，不是提案：顺序、验收、回退都写死，按阶段落 commit。

## 目标

- 新增一套皮肤只写皮肤包，`internal/app` 一行不改。
- 布局由皮肤决定：侧栏还是顶栏、网格还是货架、播放器贴底还是悬浮。
- 手机布局与桌面布局同属一套皮肤机制，各平台一份，缺了才回退。
- 皮肤由开发者随包提供、编译进二进制；设置页在已注册皮肤之间切换，切换即时生效并持久化。

## 非目标

- 不做 Go plugin、WASM 或任何运行时加载的第三方代码。皮肤是编译进二进制的 Go 包，不是外部可执行物。
- 本期不做用户侧数据皮肤：不读外部 `skin.json`，不做导入导出。目前只允许使用开发者给的皮肤。
- 皮肤不联网、不碰播放器、不碰导航栈。行为只走 `scene.Action`。
- 不重写 MyGo 组件库：皮肤仍然产出 `ui.Element`。
- 本期不做皮肤市场、在线安装、评分。

## 基线（2026-12，未改造）

| 指标 | 值 | 位置 |
|---|---|---|
| 皮肤判定 | `milkTheme() bool`，19 处调用 | internal/app/ui_milk.go:32-37 |
| 色板引用 | `a.pal` 117 处（非测试） | internal/app/ui_kit.go:14-59 |
| 硬编码颜色 | 49 行 `ui.Hex(`，散在 13 个文件 | 见「硬编码清理」 |
| 手机 UI | 1903 行（非测试）在 app 包 | internal/app/ui_milk_*.go |
| 页面分支 | 13 页 switch | internal/app/ui_main.go:429-475 |
| 元素构造点 | 非测试 1876 处 `ui.`；Text 284 / Box 160 / Row 148 / Column 140 / ButtonBase 73 / Icon 65 | internal/app |

## 目标结构

```
internal/skin/
├── skin.go      注册表、Resolve、Extends 合并、Platform
├── theme.go     令牌、Light/Dark、派生色、WindowBackground
├── style.go     Style 函数字段 + classic 默认实现
├── env.go       Env、Assets、State 句柄、Cover
├── preview.go   设置页缩略预览（同一份场景现画）
├── scene/       纯数据：Scene / Block / Action（禁止 import internal/app）
├── classic/     桌面骨架：侧栏、13 页、播放条、Now Playing；手机单列骨架
└── milk/        令牌覆盖 + 4 个 Style 覆盖 + 现有手机布局
```

依赖方向单向：`internal/app` → `internal/skin` → `github.com/egoist/mygo/ui`。`internal/skin/scene` 不依赖 app，也不依赖 ui。

## 契约

```go
type Skin struct {
	ID, Name, Author string
	Extends          string              // 先并父皮肤，再盖自己的
	Theme            Theme               // Light 与 Dark 各一份令牌
	Style            func(*Style)        // nil 表示完全沿用父皮肤
	Layout           map[Platform]Layout // Desktop / Phone
}

type Layout interface{ Build(env *Env, sc scene.Scene) ui.Element }

type Style struct {
	Section func(*Env, scene.Section) ui.Element
	Card    func(*Env, scene.Cover) ui.Element
	Row     func(*Env, scene.TrackRow) ui.Element
	Nav     func(*Env, scene.Nav) ui.Element
	Player  func(*Env, scene.Player) ui.Element
}

type Env struct {
	*ui.Context
	Theme  Theme
	Assets Assets
	Do     func(scene.Action)
	State  func(key string) any
	Cover  func(scene.Cover, float32) ui.Element
}
```

`Style` 用函数字段而不是接口：皮肤只覆盖想改的方法，其余落回 `classic.Style()`。`Theme` 只放数据，可序列化：内置皮肤与将来的数据皮肤共用同一套解析，本期只加内置皮肤。

## 阶段

### A 令牌化 —— 已完成（2026-12-05）

**目的**：把颜色收进一个可合并的结构，删掉三套色板函数。

实际落地与草案的差异记在这里，免得照旧计划找文件：

- `palette` → `skin.Tokens`，字段导出：`Dark, BG, Sidebar, Text, Muted, Faint, Hairline, Hover, Press, Accent, OnAccent, CardShade, Selected`。`Apply(*ui.Theme)` 重涂全部表面，`Tint(*ui.Theme)` 只染色强调色。
- 令牌从「一份」变「每皮肤明暗各一份」：`Skin{ID, Name, Hint, KeepsMaterial, Icon, Light, Dark}`，`Skin.Tokens(*ui.Theme)` 按外观挑。
- `KeepsMaterial` 取代原先零散的材质判断：true 表示保留系统材质、只染色（原生桌面），false 表示整套重涂（奶蛙；两套皮肤在手机上都重涂，因为手机自己画表面）。
- 删 `paletteFor`、`milkPalette`、`appPalette`、`applyPalette`、`selectedTextFor`。app 侧只剩四个入口：`skinOf()`（本平台选中的皮肤）、`tokens(*ui.Theme)`（给视图读的令牌）、`paintTheme(*ui.Theme)`（涂到主题并返回令牌）、`selectedText()`。
- `internal/app/ui_milk.go` 拆成三个文件：`ui_skin.go`（皮肤管线 + `themePicker`）、`ui_milk_art.go`（蛙肚播放键、眼睛、章节图标这些美术件）、`ui_phone_collection.go`（手机歌单/专辑/歌手头部与行）。原来 `ui_milk_*` 那批手机布局文件已改名 `ui_phone_*`，`milk` 前缀只留给奶蛙皮肤自己的东西。
- `themePicker` 遍历 `skin.All()`，每张卡用该皮肤自己的令牌画预览，图标取 `Skin.Icon`。

**碰**：internal/skin/{skin.go,native.go,milk/skin.go}（新建）；internal/app/{app.go,ui_kit.go,ui_skin.go,ui_milk_art.go,ui_phone_collection.go,ui_main.go,ui_settings.go,ui_nowplaying.go,ui_mobile.go,ui_phone_mini.go}。

**没做**（留到 B/C）：19 处 `milkTheme()` 分支、49 处 `ui.Hex(` 都还在。A 期只把颜色收进令牌，没搬组件形状。

**完成证据**：`go build ./...`、`go vet ./internal/app` 干净；`go test ./internal/skin/...` 与主题/手机测试全绿；旧色板函数名 grep 为 0。

**兼容**：`settings.json` 字段名不变；点原生皮肤现在写 `"native"`，`"system"` 与空串仍解析为原生，旧配置不用迁移。

**回退**：单 commit，可整体 revert；令牌是纯数据，不涉及交互。

### B 样式集 —— 进行中（2026-12-05 落三批）

**目的**：把「组件长什么样」从调用点挪进 `classic.Style`。

**已落地**：区块标题与播放键这两类先搬，因为它们是奶蛙唯一改形状的控件。

- `internal/skin/style.go`：`Platform`（Desktop/Phone）、`Icon`（IconPlay/IconPause/IconNote）、`Env`、`Section{Title, Size}`、`PlayButton{Box, Icon, Playing, Color}`、`Style{Section, PlayButton}`、`Merge(base, over)`。`Style` 用函数字段，奶蛙只填这两个，其余由 `Merge` 落回 classic。
- `Env` 比草案窄，只放现在需要的：`*ui.Context`、`Tokens`、`Platform`、`Icon func(Icon) *ui.SVG`（app 交自己的图标，皮肤不复制美术件）、`PlayIcon func(*ui.Context, ui.Element, bool, float32)`（app 交 `playPause`，动画只有一份）。`Do`/`State`/`Cover` 等到 C 期真正需要时再加。
- `internal/skin/classic/style.go`：桌面纯文本标题 / 手机 note 胶囊；桌面动画圆钮 / 手机实心 Accent 圆。原 `ui_kit.go` 的 `roundButton`、`playPause` 仍留给别处，classic 通过 `Env.PlayIcon` 复用同一份动画。
- `internal/skin/milk/style.go`：奶蛙的胶囊（桌面 24×16、手机 21×14，`skin/milk` 自带眼睛 SVG）与蛙肚播放键；`playShell` 与 `belly` 从 `internal/app/ui_milk_art.go` 搬来。该文件已删除，`milkTheme()` 移到 `ui_skin.go`。
- app 侧：`skin.Skin` 加 `Style Style` 字段；`ui_skin.go` 加 `milkTheme()`、`env(*ui.Context)`、`styleOf()`（`skin.Merge(classic.Default(), skinOf().Style)`）与 `appIcon`。`section`（ui_pages.go）、`phoneSectionTitle`、transport（ui_player.go:336-348 的三分支）、手机迷你条与 `ui_mobile.go` 的播放键全部改走 style；19 个 `section` 调用点没动，外边距留在 `app.section` 里，所以链式 `.Margin` 仍能覆盖。

**第二批（同日）**：歌单卡与榜单卡也搬了。

- `Style` 加 `PlaylistCard func(*Env, Card) ui.Element` 与 `ChartCard func(*Env, Chart) ui.Element`；`Icon` 加 `IconHeadset`，`Env` 加 `Cover func(*ui.Context, Cover, ...float32)`。
- 数据是值，不是闭包：`Card{Name, Sub, Cover{URL, PX}, PlayCount string, Play func()}`、`Chart{Name, Freq, Cover, Lines []ChartLine}`。播放数由 app 先 `plays()` 格式化，皮肤不碰数字格式；`PlayCount` 空串不画胶囊，`Play` nil 不画播放键。
- `internal/skin/classic/card.go`：封面卡（hover 上浮 3px 与阴影、播放数胶囊、hover 才现的播放键、手机常显）与榜单卡（84×84 封面、名称+频率、前三行名次）。
- app 侧：`ui_pages.go` 的 `coverCard`/`chartCard` 只剩组数据与 `.Clicked()`，`coverPlayButton` 删除；`env` 加 `Cover` 包装 `coverFill`，`appIcon` 加 `IconHeadset`。`ui_search.go:245`、`ui_podcast.go:516` 的调用点没动。

**第三批（同日）**：侧栏与页头也搬了。

- `Style` 加 `Brand`、`SearchField`、`NavItem`、`Heading` 四项。`Brand` 是可选画法（nil = 没有品牌行，原生就是这样），自带 `Art *ui.Bitmap` 让皮肤决定放不放应用图标；`Search` 把输入框内容以 `Input func(*ui.Context, anchor ui.Element) ui.Element` 交给 app，弹层仍由 app 挂在 `anchor` 上；`Nav` 带 `Selected`，点击仍由 app 处理；`Heading` 带 `Compact`，手机页头重复顶栏名字时只留副行。
- `internal/skin/classic/parts.go`：原 `heading`、`navItem`、`searchField` 的画法逐行搬入，颜色全取 `Env.Tokens`（选中态用 `Tokens.Selected`）。
- `internal/skin/milk/style.go`：`brand`（40 高、32 图标、15/700 名字）。`milkTheme()` 的调用点从 9 处降到 8 处（侧栏品牌行不再判皮肤）。
- app 侧：`ui_pages.go` 的 `heading` 只剩手机折叠判断后交 `skin.Heading`；`ui_main.go` 的 `navItem` 变一行；`ui_suggest.go` 的 `searchField` 拆成两层——外壳交 style，`searchInput` 保留 combobox、建议、弹层与提交逻辑，弹层锚点从字段元素改为传入的 `anchor`。`appIcon` 加了 `IconSearch`。

**没做**（有意留下）：`trackRows` 的行、`pillButton`/`iconButton`、迷你条阴影。行的视觉本来就是令牌驱动、交互全在 app（拖拽、菜单、多列、手机 collection 另有一套），把它拆成样式会换来一大片 API 而没有皮肤差异；等真有皮肤要改行的排布时再动。迷你条阴影与手机场景色属于 C 期场景，不在 B 里搬。

**完成证据**：`go build ./...`、`go vet ./internal/app ./internal/skin/...`、`gofmt -l internal` 干净；`scripts/with-mygo-fix.sh go test ./internal/skin/... ./internal/app` 全绿（app 115.2s）；主题/手机播放相关测试 `-count=5` 通过。视觉回归用 HEAD 基线对比：12 张桌面帧（两种皮肤 × 明暗 × home/playlist/settings/volume/nowplaying/native）与 24 张手机帧逐像素相同；卡片搬完再渲一遍，两批帧都仍然逐像素相同（app 110.2s）。

**回退**：样式函数是纯渲染，revert 只损失新皮肤能力。

### C 场景化

**目的**：`content()` 从渲染器降级为场景构造器，13 页渲染搬进 `skin/classic`。

按页拆四个 commit，每页独立验收：

| 批次 | 页面 | 场景字段 |
|---|---|---|
| C1 | home | Hero、Shelf、ChartList、Loading |
| C2 | playlist、album、artist、daily、charts | Header、TrackList、Tabs、Skeleton |
| C3 | search、podcasts、podcast、mine、user、settings | Header、List、Empty、Toast |
| C4 | nowplaying、player bar、queue、lyrics | Player、Queue、Lyrics、Pane |

- `content()` 只 `switch a.route.page` 造 `scene.Scene`，不再调用 `ui.*`。
- 滚动与列表状态从 `a.pageScroll`/`a.trackList` 挪进引擎的 keyed store，key 沿用 `a.route`，切皮肤不丢位置。
- 行为通过 `scene.Action`：Open、Play、Seek、Like、Menu、Back、Forward、Shuffle、Volume。

**C1 —— 桌面首页已完成（2026-12-05）**

- 新包 `internal/scene` 只放数据，不 import app，也不 import skin：`Page`（`PageHome`…`PageSettings`，前缀是因为 `Home` 本身是场景类型）、`Target{Page, ID, Query}`、`Action{Kind, Target}`（`Open` 去某页、`Play` 播某歌单、`Retry` 重载失败内容）与 `Valid()`、`Picture{URL, PX}`、`Card`、`Chart`、`Line`、`Block`、`Home{Hello, Date, Loading, Error, Retry, Daily, Blocks}`。
- `internal/skin/page.go`：`Page{Scroll, Top, Bottom, Pad, Side, Heading, Section, SectionTop, MarkStart, MarkEnd}` 是首页要的版心与滚动状态；`Pages{Home func(*Env, scene.Home) ui.Element}` 与 `MergePages`；`(*Env).Columns(min)` 按窗口宽减侧栏与内边距算列数，皮肤不自己量窗口。
- `Env` 加五项：`Style`（已 Merge 的样式集，渲染器不必再查注册表）、`Page`、`Do func(scene.Action)`、`DailyCard`、`Skeleton`。后两项是过渡缝：每日推荐卡与骨架同时被 daily 页用，等 C2 随 daily 页一起搬，现在由 app 挂在 Env 上。
- `internal/skin/classic/home.go`：`home` 是原 `homePage` 的直译——`Scroll` 带 `TrackScroll(a.pageScroll)`、顶底间距 `Page.Top+12` / `Page.Bottom+48`、页头 `Heading`、加载时 `Skeleton`、失败时 `homeRetry`（居中的说明 + 重试键），其余按 Block 画 `Section` + `Grid`；榜单列数 `min(4, max(2, Columns(260)))`，歌单 `Columns(168)`、`GapX(20) GapY(28)`。
- **渲染器不做截断**：`今日为你推荐` 的条数在 scene 构造时按 `a.columns*2` 截好，渲染器只画收到的数据。这样截断与列数同源，皮肤换列宽不会和 app 的截断打架。
- app 侧新文件 `internal/app/ui_scene.go`：`pageEnv`（把 style/page/do/hooks 装进 Env）、`homeScene`（问候 + 日期 + 三个区块 + 空/加载/错误）、`playlistCards`/`chartCards`（值，不是闭包）、`do`（Retry→loadHome、Play→loadPlaylist、Open→pageOf→open）、`pageOf`（scene 页名到 `pageKind` 的 13 个 case）。`homePage` 本体只剩两行。
- 范围取舍：手机首页 `phoneHomePage` 不动，等 D 期（手机布局本来就是奶蛙的，先搬会让 D 的改动面翻倍）；`chartsPage` 不动，它是独立页面，归 C2；每日推荐卡与骨架留在 app，走 Env 钩子。

**完成定义**：`internal/app` 非测试代码里 `ui.Text/ui.Row/ui.Column/ui.Box/ui.ButtonBase/ui.Icon` 调用只剩窗口骨架（`<= 40` 处并列入白名单）；每页交互测试绿；`NM_FRAMES` 出图与改造前对比一致。

**回退**：按页 revert；场景与渲染分属两个包，互不牵连。

**C2 —— 排行榜已迁（2026-12-05，第一批）**

- `scene.Charts{Loading, Error, Retry, Official, Rest}`；`skin.Pages` 加 `Charts`，`MergePages` 同步补齐。
- `classic/home.go` 里能共用的件改成中性名：`pageGap`、`pageBottom`、`pageRetry(e, msg, retry)`、`pageCard`、`pageChart`；新文件 `classic/charts.go` 直接复用，`DefaultPages()` 返回 `{Home, Charts}`。
- 渲染器：`Heading("排行榜", "每日更新")` → 加载时 `Env.Skeleton` → 失败时 `pageRetry` → 榜单卡按 `min(4, max(2, Columns(260)))`（手机 1 列）排，余下的进「全部榜单」段、`Columns(150)` 网格；空场景（无榜单也无错误）同样落到重试。
- app 侧：`chartsScene()` 造场景（`Loading = len(charts)==0 && homeLoading`，`Official` 取前 4，`Rest` 取余下）；`chartsPage` 只剩两行，原加载分支抽成 `chartsSkeleton` 挂到 `Env.Skeleton`；`pageEnv` 不再默认装首页骨架，`homePage` 与 `chartsPage` 各自设置。顺手删掉不再被调用的 `chartCols`、`chartCard`。
- 集合页（playlist、album、artist、daily）都压在 `trackRows` 上，行本身先搬：`skin.Track` 描述一首歌（编号、标题、别名、艺人与专辑链接、封面、时长、播放/可播/喜欢、推荐理由、是否有专辑列），`Style.TrackRow` 画整行，`Env` 加三个钩子——`Bars`（播放中的跳动条）、`Like`（红心，语法与 `DailyCard` 同）、`Thumb`（带占位与淡入的封面，行内尺寸由样式定）。菜单、点击播放、`songItems` 仍由 app 在拿到行之后挂上去；标志行播放态的 bars 与红心状态走 `skin.Track`。
- 行的链接（艺人、专辑、播客）改由样式直接派发 `scene.Open`，`skin.Link` 因此带上 `Page`：一集的嘉宾与播客都指向播客页，普通歌的艺人/专辑各自指向艺人页/专辑页。`trackRows` 的行环境要装 `Do`（`a.do`），否则点击链接会踩空。
- 验收：`TestDesktopMilkFrames` 新增 charts 场景，14 张桌面帧与改造前逐像素一致；23 张手机帧同样一致；`internal/app` 106.5s、`internal/skin` 1.9s 全绿。

**C2 —— 集合页页头与列表标题已迁（2026-12-05，第二批）**

- `skin.Collection` 描述一页的头：`Kind`、`Title`、`Cover`、`Art`（自绘封面，日推把日期画在封面之上）、`Round`（歌手圆像）、`Meta func(*ui.Context)`（app 画署名/链接行，样式决定位置）、`Description`、`Actions func(*ui.Context)`（app 画按钮，样式决定行距）、`Tail func(*ui.Context)`（头部内部的下沿，如歌手页的分段控件）、`Bottom`、`Compact`、`Expanded`、`OnExpand`。
- `classic/collection.go`：桌面 212 图 + 28 间距 + 30/800 标题 + 底部 26（歌手 8）；手机紧凑版 76/68 图、23/750 标题、简介两行 + 「展开/收起」，外层 20,16,16,16 与 13 间距。`Style.Collection` 承接 playlist、album、artist、daily 四个桌面页头与三个手机紧凑页头；手机日推仍走同一套桌面式页头，尺寸由样式按平台选 132/22/16。
- `skin.TrackHeading` + `Style.TrackHeading`：手机列表上方的标题行（`Section`、条数、更多菜单、播放键），app 只传标题、条数与回调，视觉与按钮全在样式里。`Icon` 因此加 `IconMore`。
- app 侧：`playlistHeader`/`albumHeader`/`artistHeader`/`dailyPage` 头段各只剩组数据；`phoneCollection` 结构与 `collectionHeaderPhone` 删除；`phoneTrackHeading` 变一行；`env` 装上 `Style`（`a.styleOf()`），样式里的 `section` 复用合并后的 `Section`。
- 验收：桌面帧从 14 张扩到 20 张（新增 album、artist、daily 三个场景），与改造前逐像素一致；23 张手机帧（含 album、artist、daily）同样一致；`internal/app` 104.7s、`internal/skin` 0.6s 全绿；契约测试补上 `TrackRow`/`Collection`/`TrackHeading`。

**C3 —— 搜索与目录的结果件已迁（2026-12-05，第一批）**

- 样式新增六个件：`Segmented`（等宽分段控件，选中段浮在滑动的胶囊上，`OnPick` 报告用户选了哪一段）、`ArtistCard`（圆形头像 + 名字）、`AlbumCard`（封面 + 名字 + 艺人/年份）、`UserRow`（头像 + 昵称 + 签名）、`PodcastRow`（封面 + 名字 + 主播/期数 + 简介）、`Empty`（列表为空时的那句话）。
- 选择留在 app：分段控件只在用户换了段时回调，app 自己改 `a.artistTab` / 搜索类型 / 外观模式；专辑卡的「艺人页不重复写艺人名」、播客行的主播与期数、用户签名仍由 app 组装成字符串，样式只负责怎么画。
- `segmented` 从自由函数变成 `(*app).segmented`：套一层 `Style.Segmented`，把选中段写回调用方的 `*int`，返回是否换了段——五个调用点（搜索类型、歌手分段、私人 FM 模式、外观、刘海字体）不用改逻辑。
- `artistCard`、`albumCard`、`userRow`、`podcastRow`、`empty` 各自缩成「组数据 + 调样式 + 处理点击」，封面走 `Env.Cover`/`Env.Thumb`，尺寸与取图 px 保持原值。
- 验收：`TestCatalogFrames` 的 24 张目录帧（五种搜索结果、歌手的三个 tab、专辑、用户、播客、播客列表的明暗）与改造前逐像素一致；桌面 20 张、手机 23 张同样一致；`internal/app` 105.7s、`internal/skin` 2.1s 全绿；契约测试补齐六个件。

**C3 —— 播客列表页已迁（2026-12-05，第二批）**

- `scene.Podcasts{Loading, Error, Retry, Blocks}`；`skin.Pages` 加 `Podcasts`，`MergePages` 同步；`Env` 加 `Foot func(*ui.Context)`，由 app 挂 `pageFoot`（正在加载 / 失败重试，以及滚到底自动翻页），渲染器只在页尾调一次。
- `classic/podcasts.go`：版心与 `Scroll` 同首页，加载走 `Env.Skeleton`，失败或空场景走 `pageRetry`；三个段（我的订阅、精选播客、热门播客）只画非空的，首段 `Margin(0, 0, 14, 0)`、其余 `SectionTop`，网格 `Columns(150)`、`GapX(20) GapY(28)`，末尾调 `Env.Foot`。
- `Page` 加 `Compact func(title string) bool`，`classic.pageHeading` 用它决定手机是否折掉页名：与顶栏重复时只留副行，没有副行就整块不画。排行榜与播客页都改用它，顺手修掉 C2 起手机端多显示一遍「排行榜」的回归。
- app：`podcastsScene()`（加载、错误、重试都带 `PagePodcasts`，三段只收非空），`podcastCards()`（Sub 依次取最新一期 / 推荐语 / 主播，Count 走 `plays`，Open 与 Play 都指向播客页）；`podcastsPage` 只剩三行，加载分支抽成 `podcastsSkeleton`；`do` 的 Retry 按 `Target.Page` 分派（播客 → `loadPodcastTab`，其余仍 `loadHome`），Play 补上 `PagePodcast` → `playPodcast`。
- 验收：`TestCatalogFrames` 24 张与改造前逐像素一致（首轮漏掉非首段的 `SectionTop`，已修）；桌面 20 张一致；手机 23 张里 charts 与 podcasts 回到旧基线（home、search、daily 的差异来自问候语与日期随时钟变化，np-comments 是评论动画，均与本次无关）；`internal/app` 106.1s、`internal/skin` 0.7s 全绿；契约测试补齐 `Charts`、`Podcasts` 两个页面。

**C3 —— 播客页已迁（2026-12-05，第三批）**

- 场景：`scene.PodcastHeader{Kind, Title, Picture, Host, HostID, Meta, Desc, Subscribed, Play, Subscribe}`、`scene.Program{ID, Title, Date, Length, Picture, Playing, Playable, Liked, Play}`、`scene.Podcast{Header, Loaded, Programs}`；`Target` 加 `Index`（从哪一期开始播），`Kind` 加 `Subscribe` 与 `PlayProgram`。
- 播放动作分两种：卡片与页头的「播放」仍走 `scene.Play` → `playPodcast`（页与节目可能还没加载，等加载完再播）；节目行走 `scene.PlayProgram` + `Index` → `playProgram`（行已存在，立刻从这一期播）。不拿 `Index == 0` 当哨兵，免得第 0 期与「从头播」混淆。
- 样式：`Style` 加 `PodcastHeader`、`Program`，`classic/podcast.go` 复刻原页头（桌面封面在左、手机封面在上）与节目行（播放中底色、悬停色、日期、时长、心形、跳舞条），本地 `pillButton` 保留原按钮的 hover 增亮与按下缩放；`Pages` 加 `Podcast`。
- 只有 app 知道的两件事走 `Env`：`LikeProgram func(*ui.Context, int64) ui.Element`（按节目 id 找到那一行再画心形，手机上常显、桌面上悬停才显），以及既有的 `Bars`、`Foot`；骨架仍留在 app 早退，渲染器只收已有页头的场景，避免滚动容器与骨架列之间出现像素差。
- `Page` 加 `Inset`：播客页的版心与集合页一样按 `pageInset()` 缩进，和按 `pad()` 缩进的首页/列表页不同。首轮误用 `Pad`，整页内容比基线左移 14px，加了字段才归位。
- 验收：`TestCatalogFrames` 24 张（含 podcast 明暗两帧）与 HEAD 逐像素一致；手机 23 张里 podcast 一致，其余差异仍只来自问候语、日期与评论动画；`internal/app` 132.0s、`internal/skin` 2.1s 全绿，播客交互测试 `-count=5` 通过；契约测试补 `PodcastHeader`、`Program` 与 `Podcast` 页。

**C3 —— 用户页已迁（2026-12-05，第四批）**

- 场景：`scene.UserHeader{Kind, Title, Picture, Meta, Desc}`、`scene.PodcastRow{Key, Name, Meta, Desc, Picture, Open}`、`scene.ArtistCard{Key, Name, Picture, Open}`、`scene.User{Header, PlaylistsLoading, Playlists, PodcastsShown, Podcasts, ArtistsShown, Artists}`。
- 样式：`Style` 加 `UserHeader`（桌面圆头像在左、手机圆头像在上），`Pages` 加 `User`；`classic/user.go` 复刻三段——创建的歌单（`PlaylistCard` + `Empty`）、订阅的播客（`PodcastRow`，`Columns(340)`、`Margin(0, -12)`）、关注的歌手（`ArtistCard`）。
- 歌单还在路上时页头已经画出来，骨架不能整页替换，所以 `Env` 加 `SkeletonCards`：app 只在用户页挂上「一格格歌单卡」的 shimmer，渲染器在 `PlaylistsLoading` 时调它。
- 只有本人页面才请求并展示订阅与关注：`userScene` 沿用 `profile.UserID == id` 的判断，非本人时两个 `Shown` 保持 false。
- 验收：`TestOwnPageFrames` 的 1200×1200 本人页明暗两帧与 HEAD 逐像素一致；目录 24 张全一致；手机 23 张里 user 一致，其余仍是问候语、日期与评论动画；本人页交互测试 `-count=5` 通过；`internal/app` 123.1s、`internal/skin` 0.6s 全绿；契约测试补 `UserHeader` 与 `User` 页。

**C3 —— 搜索页结果区已迁（2026-12-05，第五批）**

- 场景：`scene.Results{Title, Sub, Tabs, Active, Loading, Empty, Artists, Albums, Playlists, Users, Podcasts}`，新类型 `scene.Tab{Label, Open}`、`scene.AlbumCard{Key, Name, Meta, Picture, Open}`、`scene.UserRow{Key, Name, Signature, Picture, Open}`；五种结果的切片互斥，当前结果类型只有一种非空。
- 换段是一次动作：`scene.PickTab` 带 `Target{Page: PageSearch, Query, Index}`，`do` 里按 `searchKinds` 换成对应 kind 再 `show`。分段控件只在真的换了段时回调，点当前段不会重开。
- `Pages` 加 `Results`；`classic/results.go` 复刻原来的页面：`pageHeading`（“query” + 搜索结果计数）、`Segmented`、按类型画艺人/专辑/歌单网格或用户/播客行、`Env.SkeletonCards`（app 配成 156 宽歌单骨架）、`Env.Foot`、空态「没有找到相关结果」。
- 单曲仍走 app 的 `trackRows`：列表容器（虚拟滚动、随滚动的页头、`underTop/underBottom` 标记）还在 app 里，等列表契约后再迁；单曲页的页头也仍由 `searchHeader` 画。
- 验收：`TestCatalogFrames` 24 张（含 search-artists/albums/users/podcasts 明暗两套）与 HEAD 逐字节一致；新增 `TestSearchKindFromResults` 验证在结果页点「用户」换段，`-count=5` 通过；全量 `./internal/...` 全绿（app 102.0s）。

**C3 —— 设置页已迁（2026-12-05，第七批）**

- 场景：`scene.Settings{Section, Back, Groups}`，新类型 `scene.SettingsGroup{Title, Links}` 与 `scene.SettingsLink{ID, Title, Value, Open}`。列表与某一节共用一份页面描述；`Back` 只决定滑入方向，回去时反向滑。
- 样式：`Style` 加 `SettingsGroup`（一张带标题的卡，手机上是一段圆角行）、`SettingsRow`（名称、说明、行尾控件）与 `SettingsLink`（设置列表里的一行，带当前值与箭头）；`skin.Icon` 补 `IconForward`。`Pages` 加 `Settings`；`classic/settings.go` 按原像素复刻：240ms 滑动、列表分组、节的滚动区。
- 设置控件仍是 app 的：各节的行由 `settingsSectionBody` 生成，渲染器通过 `Env.SettingsBody(Context, id)` 把节的滚动区交给 app 填；列表的摘要仍由 `settingsSummary` 算。窗口里的设置页（侧栏 + pane）这轮没动，只换了它用的分组与行部件。（P0 第六切片已把正文迁成 `scene.SettingsBody` + `Style.SettingsBody`，此段是当时的记录。）
- 验收：设置相关的桌面与手机帧（含 phone-settings、settings 明暗、segmented）与 HEAD 逐像素一致；`phone-np-comments` 两次运行彼此也不同（评论滚动条随真实时钟淡出），与本次改动无关。新增 `TestPhoneSettingsNavigation`（点「缓存」进节、返回列表并标记反向滑）`-count=5` 通过；契约测试补 `SettingsGroup`、`SettingsRow`、`SettingsLink` 与 `Settings` 页。

**C3 —— 我的页已迁（2026-12-05，第六批）**

- 场景：`scene.Mine{Hello, Entries, Created, Saved}`，新类型 `scene.MineEntry{Label, Open}` 与 `scene.PlaylistRow{Key, Name, Sub, Picture, Open}`。入口仍只是四个去向；制作人是空是歌单曲目数的取舍留在 app 组数据时做。
- 样式：`Style` 加 `MineRow`（图标方块 + 名称，可带副行）与 `PlaylistRow`（封面、名称、副行）；`Pages` 加 `Mine`；`classic/mine.go` 复刻原页——页头、四条入口、两个歌单段、末尾账户行。入口的图标由它打开的画面决定（日推/电台/榜单/设置），所以场景不带 SVG；`skin.Icon` 为此补了四个字形，app 的 `appIcon` 接上现有图标。
- 账户行仍由 app 画（登录态、头像、下拉菜单都是 app 的状态），走 `Env.Account`：渲染器只在页尾调一次，手机播放器里「添加到歌单」的旧行也改成调 `Style.PlaylistRow`，皮肤换了行就一起换。
- 验收：`TestPhoneFrames` 23 张（含 phone-mine）与 HEAD 逐像素一致；新增 `TestPhoneMineNavigation`（点「每日推荐」与「通勤路上」）`-count=5` 通过；全量 `./internal/...` 全绿（app 103.8s、skin 0.35s）；契约测试补 `MineRow`、`PlaylistRow` 与 `Mine` 页。

**C3 —— 搜索单曲列表已迁（2026-12-05，第八批）**

- 场景：`scene.Track{ID, Number, Title, Alias, Artists []Link, Album Link, Picture, Covers, Length, Playing, Playable, Liked, Reason, Play}`，以及 `scene.Link{Name, Page, ID}`；`scene.Results` 加 `SongsShown` 与 `Songs`。`SongsShown` 区分「单曲页没有结果」与「别的类型没有结果」，空态仍由渲染器画。
- 列表契约：`skin.Page` 加 `List *ui.ListState` 与 `TrackScroll *ui.ScrollState`；`Env` 加 `TrackLike(Context, index)` 与 `TrackMenu(index)`。`classic/results.go` 的 `songResults` 现在拥有虚拟列表、随列表滚动的页头、页脚、`MarkStart/MarkEnd` 与像素边距；行本身仍走 `Style.TrackRow`。app 只提供按 index 取心的 `likeButton`、`songItems` 菜单和 `scene.PlayTrack` 的播放处理。
- 页头复用 `resultsHeader`：普通结果页与单曲列表画同一份标题和分段控件，换段仍走 `scene.PickTab`。加载中的骨架仍由 app 的 `trackSkeleton` 画，它需要页头，所以保留 `searchHeader` 仅给骨架用。
- 验收：`TestCatalogFrames` 24 张与基线 worktree（HEAD 9f5d285）逐像素一致；新增 `TestSearchSongPlays`（点搜索结果里的「迷星叫」从该首播放）`-count=5` 通过；`TestSearchKindFromSongs`、`TestSearchKindFromResults` 仍通过；全量 `./internal/...` 全绿（app 102.3s、skin 0.38s）。

**C4 —— 播放条已迁（2026-12-05，第一批）**

- 场景：`scene.Player{HasTrack, Title, Artists []Link, Picture, Liked, Playing, Loading, Position, Duration, Picked, Error, Under, Shuffle, Repeat, CommentsActive, Open, Comments, Queue}`；`scene.Repeat` 三值（Off/All/One）。播放、上一首、下一首、随机、循环、打开正在播放、评论、队列都是 `scene.Kind`，`Action.Valid()` 相应放宽为「有目标页或不是零值 Open」。
- 样式：`Style.PlayerBar` 承接整条播放条（底边、封面信息、控制键、进度、评论/队列/音量）；`Env` 加 `PlayerLike`、`PlayerVolume`、`PlayerScrubber` 三个钩子，红心、音量弹层与拖动进度仍由 app 画。`Scrubber` 带轨道、填充与烟雾三色。`Icon` 补上一首/下一首/随机/循环/单曲循环/下箭头/评论/队列。
- `classic/player.go`：绝对贴底的 84 高条，三段布局与旧 `playerBar` 1:1；封面用 `Env.Thumb`（阴影挂在封面上，不能挂在包住封面的方块上，否则圆角外会露出白底）；状态副行依次让给`Picked`、缓冲、错误。
- app：`playerBar` 只留 `tickTimes`、picked 清理、三个钩子与 `scene.Player`，动作交给 `do` 的新 case（`TogglePlay/Previous/Next/CycleRepeat/ToggleShuffle/OpenNowPlaying/OpenComments/OpenQueue`）；`playerScene` 组数据。`env` 不装 `Do`，播放条自己补上，否则动作踩空。
- 验收：桌面 20 张明暗帧与基线 worktree（HEAD 301b972）逐像素一致，手机 23 张只剩 `phone-np-comments` 的时钟差异；`TestPlayerBar*` 全过。

**C4 —— 正在播放外壳已迁（2026-12-06，第二批）**

- 场景：`scene.NowPlaying{Top, Fullscreen, Title, Artists []Link, Album Link, Liked, Source, Position, Remaining, Quality, Loading, Playing, Shuffle, Repeat, Tabs, Active}`；`scene.Tab` 加 `Count` 与 `CountText`，评论标签的滚动计数由 app 通过 `Env.NowPlayingCount` 提供。`ShowPane`、`CloseNowPlaying`、`ToggleFullscreen` 是新的动作。
- 样式：`Style.NowPlaying` 承接整个标准外壳（底色、顶栏、封面信息、进度、控制、标签与右栏容器）；右栏内容仍由 app 通过 `Env.NowPlayingPane` 填，舞台与律动墙暂时走旧路径。`Env` 另有 `NowPlayingBackdrop/Cover/Radio/Like/Menu/Scrubber/Volume/WindowControls/PaneTop/Accent` 钩子，`Icon` 补展开与收起。
- `classic/nowplaying.go`：整页 1:1 复刻；右栏高度由 `Env.NowPlayingPaneTop` 用封面顶边与标签底边算出 `max(coverTop-y, npTabsHeight+8)`，所以标签换行或隐藏时列高仍跟旧版一致。评论数用 `rollCount` 保持数字滚动。
- app：`nowPlayingView` 先 `commentsFor` 再 `settleNPPane`，然后按 pane 分叉；`nowPlayingScene` 组数据，`do` 加三个新 case。`TestEpisodeComments` 与 `TestCommentCountHoldsWhileLoading` 恢复通过。
- 验收：桌面 20 张帧与基线 worktree（HEAD 1652f08）逐像素一致，含 nowplaying 明暗两张；修复过艺人行漏专辑参数与 `15/SingleLine` 导致的整列上移 4px。

**C4 —— 待播清单已迁（2026-12-06，第三批）**

- 场景：`scene.Queue{Revision, Rows []QueueRow, Current, CurrentID}`；`QueueRow{Entry, Title, Artists, Picture, Length, Playable, Current}`。`Action` 加 `Entry` 与 `Revision`，新动作 `QueueJump/QueueRemove/QueueMove`，移动的目标行在 `Target.Index`。队列在动作发出后换过一代，动作即作废。
- 状态：`skin.QueueState` 带走 `ui.ListState`、拖动锚点与已滚到的行；`Sync` 在换歌时把当前行滚进视野，编辑后同一首歌换了行号则不滚，`Reset` 供面板隐藏时调用。
- 样式：`Style.Queue` 承接虚拟列表、拖动排序、手机握把、行、空态和删除按钮；`Env` 加 `QueueView` 与 `QueueMenu`。右键菜单仍由 app 按 entry 找到歌曲，`iconTrash` 与握把图标进 `Icon`。
- app：`queueScene` 按播放顺序组行，`do` 处理三个队列动作；`ui_queue.go` 从 200 行降到约 95 行。
- 验收：`TestQueue*` 与 `TestPhoneQueueFlickAndGrip` `-count=5` 通过；`queue-rest/drag/dropped` 三张帧与桌面 20 张明暗帧和基线（HEAD 0bd02aa）逐像素一致。

**C4 —— 歌词已迁（2026-12-06，第四批）**

- 场景：`scene.Lyrics{Lines, Loaded, Position, Playing, Active, Size, Center, Height}`、`LyricLine{Text, Translation, At, Words}`、`LyricWord{Text, Start, End}`；`Seek` 动作带 `At`。`Height` 是窗格给的高度，行少时据此把歌词放在中间。
- 样式：`Style.Lyrics` 承接滚动、行、逐字点亮、悬停、翻译与点击跳转；`Env` 加 `LyricsScroll`、`LyricsLag`（滑动的滞后）、`LyricsQuiet`、`LyricsCard`、`LyricsReveal`、`LyricsSkeleton`。热评压住歌词的渐隐与卡片仍在 app。
- `classic/lyrics.go`：行距、字号、缩放与淡入 1:1 复刻旧的 `timedLines`；当前行按 `(Position-Start)/(End-Start)` 把每个字从 38% 提到白，播放时每 40ms 要一帧。点击行发 `Seek`。
- app：`lyricsPaneStyled` 只留状态（换歌重置滚动、滑到当前行的目标）与场景；空歌词骨架和纯音乐路径未动；`timedLines` 仍留给字幕页。
- 验收：`TestLyrics*`、`TestLyric*`、`TestNowPlaying*` 通过；`TestDesktopMilkFrames|TestQueueFrames` 23 张与基线（HEAD 92a7e44）逐像素一致。

**C4 —— 舞台已迁（2026-12-06，第五批）**

- 场景：`scene.Stage{Lines, Loaded, Position, Active, Size, Style, Sparks, Player}`；`LyricLine` 加 `End` 与 `Duration()`（长间奏与歌词页共用）。
- 样式：`Style.Stage` 承接整块舞台与脚下的控制条；`Env` 加 `StageLight`（封面提亮的主色）、`StageQuiet`/`StageCard`（热评压住舞台的渐隐与卡片）、`StageSkeleton`。三种律动风格（流光、云阶、倾诉）与火花、逐字弹簧、间奏呼吸点、翻译与下一句都在 `classic/stage.go` 与 `classic/stage_styles.go`。
- app：`ui_stage.go` 只留 `stageLight`、`stagePane` 与 `stageScene`；风格菜单和设置仍在 app；旧舞台绘制与 `ui_stage_styles.go` 的 400 余行搬到 classic。
- 验收：`TestStage*`、`TestTilt*` 与歌词/正在播放测试通过；`TestStageFrames` 三张风格网格与 `TestDesktopMilkFrames` 20 张和基线（HEAD 68a59c7）一致（间奏呼吸点随真实时钟，差异只在三点上，重跑同样波动）。

**C4 —— 律动墙已迁（2026-12-06，第六批）**

- 场景：`scene.Wall{Queue, Player, Top, Frost, Foot, Width, Height, Lines, Active, Position}`；`Player` 加 `Album Link` 与 `Remaining`（墙脚倒计时）。
- 样式：`Style.Wall` 承接整面墙与墙脚控制条；`Env` 加 `WallView`（`WallState` 的拖动、滚动与上次带到视野的歌）、`WallBackdrop`（霜层与脚层下露出的背景）、`WallRadio` 与 `WallCover`。`classic/wall.go` 复刻布局、两轴拖动、抛掷滑行、行摆动、霜层/脚层、悬停说明、播放键、封面呼吸与墙脚进度。
- app：`ui_wall.go` 只留 `top`、歌词、env 钩子与 `scene.Wall`；队列封面按 240 取，墙歌封面按 600 取；点击封面发既有的 `scene.QueueJump`。`wallState` 从 app 的私有字段改成 `skin.WallState`，测试只改字段名。
- 验收：`TestWall*` 全套通过；`TestWallFrames` 四张（300/7 首 × 未滚/滚入霜层）与基线（HEAD 2572d62）逐像素一致；全量 `./internal/...` 全绿。

### D 手机布局入引擎

**目的**：手机 UI 不再留在 app 包；两套皮肤各有自己的手机布局。

- 1903 行手机 UI 迁进 `skin/milk/phone*.go`：`ui_milk_phone.go`、`ui_milk_search.go`、`ui_milk_mini.go`、`ui_milk_player.go`、`ui_milk_lyrics.go`、`ui_milk_glow.go`、`ui_milk_scroll.go` 全部迁走，app 包不再有 `milk` 前缀文件。
- 新写 `classic/phone.go` 单列骨架：顶栏、列表、贴底播放条，复用 `Style` 与 `Block` 的默认实现，只在容器层不同（预计 250-350 行）。
- 手机底部 sheet 的强制深色（ui_mobile.go:582-590）改成 `Theme.Tokens.Sheet`，由布局自选，不再是硬编码。
- 两套手机布局共享 `scene.Scene` 与 `Env`，差异只在容器与导航呈现；`stackNav`（internal/app/nav.go:18-30）不动。

**完成定义**：`native` 与 `milk` 在手机上各走各的布局，各出一组截图；手机 UI 测试 `-count=5` 稳定；切皮肤不丢返回栈；`internal/app/ui_milk*` 文件为 0。

**代价**：多一套手机布局要维护。压在「共享 `Style` + `Block` 默认实现 + 同一份场景」上 —— `classic/phone` 只写容器，卡片、行、播放条都调 `Style`，不重写。

**D 第一批 —— 手机外壳已迁（2026-12-06）**

- 场景：`scene.Phone{Page, Home, Greet, Title, Back, ToHome, Search, Settings, Caption, Mini}`；`scene.PhoneMini{HasTrack, Title, Sub, Picture, Playing}`；`Page` 加 `PageRadio`，动作加 `Back`、`PhoneHome`、`OpenMiniQueue`。
- 契约：`skin.Pages.Phone func(*Env, PhonePage) ui.Element`，`PhonePage{Scene scene.Phone, Body func(*ui.Context) ui.Element}`。外壳画顶栏、问候、背景与贴底播放条，页面 body 仍由 app 经 `Body` 提供，导航栈不动。`Env` 加 `PhoneMiniCover`，`Icon` 加 `IconBack`。
- 布局：`classic/phone.go` 单列骨架（52/58 高顶栏、38 圆钮、贴底 Sidebar 播放条）；`milk/phone.go` 复刻原手机外壳（62 高问候、25/750 字号、滑杆设置图标、悬浮胶囊播放条与旋转封面）。`ui_phone_pages.go` 只组装 `phoneScene`，旧 `phoneMiniPlayer` 与 `phoneSettingsIcon` 已删。
- 验收：milk 皮肤 36 张帧中 33 张与基线（HEAD 7b3343c）逐字节一致；`phone-np-comments` 只差骨骼屏动画相位，`milk-source-*-original` 两张改为新 classic 布局。`TestPhone*` 通过。

**D 第二批 —— 手机首页已迁（2026-12-06）**

- 场景：`scene.PhoneStart{Daily Card, Shelves []PhoneShelf, Error string, Retry Action, Account bool}`、`PhoneShelf{Kind, Cards, Open Action}` 与 `PhoneShelfKind`（`PhoneShelfMine/Saved/Recommend`）。
- 契约：`skin.Pages.PhoneHome func(*Env, scene.PhoneStart) ui.Element`。`classic/phone_home.go` 是单列紧凑版（104 高每日卡、68 高歌单行、页脚前留出贴底播放条的位置）；`milk/home.go` 复刻原型（154 高渐变卡、私人 FM 与电台双卡、三列/两列封面架、吉祥物与浅色电台底色）。
- 资产：`milkfrog-mascot.png` 从 `internal/app/assets` 移到 `internal/skin/milk/assets`，`milk.Mascot` 在 init 里用 `ui.DecodeBitmap` 解一次，并挂到 `Skin.Artwork`；手机搜索的空态改读选中皮肤的图案，不再直接 import milk。
- app：`ui_phone_pages.go` 的 `phoneHomePage` 只组装 `phoneHomeScene()`（每日卡、三组歌单、错误重试、账户行），旧的 `phoneDailyCard/phoneDiscovery/phoneShelf/phoneRadioRipple` 已删。
- 验收：milk 首页明暗与 360 宽三帧在基线 worktree（HEAD a4ce81d）强制 `MobileTheme="milk"` 后逐像素一致；`TestPhoneHomeShortDragOnCard`（卡片上短拖滚动、随后点击仍打开）与 `TestPhoneHomeDestinations` 通过；`TestPhone*` 全部通过（43.1s）。

**D 第三批 —— 手机正在播放外壳已迁（2026-12-06）**

- 场景：`scene.PhoneNowPlaying{ShowLyrics}`；动作加 `ShowCover`、`ShowLyrics`。`OpenQueue` 在手机上改为打开队列 sheet，桌面仍是 Now Playing 的队列面板。
- 契约：`skin.Pages.PhoneNowPlaying func(*Env, PhoneNow)`，`PhoneNow{Scene, Moving, Background, Pages}`。外壳画顶栏、收起、封面/歌词分段、歌词页的队列入口与页面内边距；`Background` 画歌曲光晕与歌词遮罩，`Pages` 仍是封面与歌词两页，保留 app 的手势、跟随和词级动画。
- 布局：`classic/phone_now.go` 复刻原来的 44 高顶栏、34 高胶囊分段与 44 圆钮；所有皮肤共用这套沉浸式正在播放，只有背景钩子按当前歌曲取色。旧的 `phonePlayerNav` 已删，app 只留 `phoneNowShell` 组装环境与场景。
- 验收：`TestPhoneNowFrames` 四张与 `TestPhonePlayerTransitionFrames` 七张和基线（HEAD 590d8f6）逐字节一致；`TestPhonePages`、`TestPhoneNowPlayingSheets`、`TestPhonePlayer` 通过。

**D 第四批 —— 手机抽屉与 Sheet 令牌（2026-12-06）**

- 令牌：`skin.Tokens` 增加 `Sheet`，原生浅/深为 `#f4f4f6/#1c1c1f`，奶蛙为 `#fffcf3/#2b271c`；契约测试同时检查 `Text on Sheet` 与 `Muted on Sheet` 的对比度。手机底部抽屉不再写死原生深色，也不再把整页临时切成原生主题。
- 契约：`skin.Style.PhoneSheet func(*Env, PhoneSheet)`，`PhoneSheet{Key, Open, Label, Detent, Background, Content}`。抽屉的遮罩、面板、拖拽、吸附与关闭都在这个函数里；app 只给打开状态、底色和内容。
- 布局：`classic/phone_sheet.go` 承接原来的 `phonePlaybackSheet`（底边升起、上沿圆角、拖到下沿关闭）。队列、评论、添加到歌单三个抽屉都用它。
- app：`npSheets` 只把内容包进 `onDarkSheet`（当前皮肤 Dark 令牌 + 深色 `ui.Theme`），因为 sheet 的内容闭包会在页面返回后才建，早先在外层切主题会被恢复掉；评论标题显式取 `a.pal.Text`。队列抽屉的 mini 与 Now Playing 用不同的 key，避免共享同一个 `ui.Local` 状态互相顶掉。
- 验收：`TestPhoneFrames` 23 张里只有 `phone-np-queue` 与 `phone-np-comments` 变化（原生深色面板由 #141416 提到 #1c1c1f，评论标题由不可读变为可读）；奶蛙队列/评论/歌单抽屉人工看过，面板为 #2b271c、文字为暗色令牌；`TestPhoneQueueFlickAndGrip`、`TestPhonePlaylistStaysOpen`、`TestPhoneNowPlayingSheets` 与 `TestPhone*` `-count=5` 通过。

**D 第五批 —— 手机封面页已迁（2026-12-06）**

- 契约：`skin.Pages.PhoneCover func(*Env, PhoneCover)`。这个页面大量依赖 app 状态（封面缓存、拖动进度、播放模式、歌曲菜单、登录），所以不做纯场景：`PhoneCover` 携带标题、歌手与专辑链接、时间、封面/添加/进度/模式回调与四个控制图标，布局交给皮肤。
- 布局：`classic/phone_cover.go` 复刻原来的封面尺寸公式、24/18/14 间距、24 号标题、16 号歌手行、92 高控制条与 68 圆播放键；链接走 `trackLink`，播客整行与播客专辑都指向播客页。控件 key 保持 `art`、`add`、`mode`、`prev`、`play`、`next`、`queue`、`progress`，旧测试照旧点得到。
- app：`ui_phone_player.go` 的 `phoneCoverPage` 只组装 `phoneCoverScene`；`phonePlayerArtwork` 保留封面缓存与占位音符，`phoneCoverLinks` / `phoneCoverAlbumLink` 负责把歌曲、播客与专辑翻成 `skin.Link`；`phoneMode` 改为返回图标元素。
- 验收：`TestPhoneNowFrames` 四张与 `TestPhonePlayerTransitionFrames` 七张和基线（HEAD 1604e81）逐字节一致；`TestPhoneFrames` 23 张里只有已知的 `phone-np-comments` 骨架动画相位不同；`TestPhoneNowPlaying`、`TestPhonePlayer`、`TestPhonePages` 通过。

**D 第六批 —— 手机歌词页已迁（2026-12-06）**

- 契约：`skin.Pages.PhoneLyrics func(*Env, PhoneLyrics)`。歌词本身仍留 app：它握着虚拟列表的 `ui.ScrollState`、跟随滚动、手动浏览延迟、边缘回弹和逐字 shader，换布局不能重写这些时序；`Lyrics` 作为回调嵌进页面中段。
- 场景：`PhoneLyrics{Title, Artists, Playing, Moving, Artwork, Like, Lyrics, Progress, Mode, Translation, Icons, TogglePlay, Previous, Next}`。封面、红心、进度条、播放模式与翻译按钮由 app 带状态画，皮肤只排版。
- 布局：`classic/phone_lyrics.go` 复刻 66 高歌曲行、49 圆封面、16/12 字号、18 间距、58 高控制行与 54 高胶囊；控件 key 仍是 `like`、`prev`、`play`、`next`、`mode`、`translation`、`progress`。
- app：`phoneLyricsPage` 只组装 `phoneLyricsScene`；`phoneLike` 单独返回红心元素，`phoneTranslation` 改为返回元素。
- 验收：`TestPhoneNowFrames` 四张与 `TestPhonePlayerTransitionFrames` 七张和基线（HEAD 677f4e0）逐字节一致；`TestPhoneFrames` 23 张仍只有已知的 `phone-np-comments` 不同；`TestPhoneNowPlaying`、`TestPhonePlayer`、`TestPhonePages` 通过。

### E 注册表与设置页切换

**目的**：皮肤列表与预览由注册表驱动，设置页不再认识具体皮肤。

**已落地（2026-12-06）**

- `skin.Register(Skin)` / `skin.Lookup(id)` / `skin.All()`；内置两套 `native`、`milk`，各自在包 `init` 里注册。`native` 在 skin 包内注册，`milk` 由 app 的 blank import 触发。
- `themePicker` 只遍历 `skin.All()`，卡片颜色取 `s.Tokens(c.Theme())`、图标取 `s.Icon`，没有 milk/system 分支。没有做整页缩略预览：页面渲染需要 app 的回调与当前播放状态，预览只承诺颜色与图标，避免为预览再造一套假场景。
- knob 没有引入：当前皮肤差异都在令牌与布局里，不需要运行时配置；将来真出现布局配方常量，再按 `Skin.Knobs` 加。
- 未知 id、空 id 与旧配置的 `"system"` 都由 `Lookup` 回退 `native`，不写回配置文件。

**完成定义**：`themePicker` 里写死的 milk/system 两个分支消失；加第三套内置皮肤只加一个包 + 一行 blank import；切换后两个窗口同步重绘。三项均已满足，`TestDesktopThemeSelection`、`TestMilkThemeSelection` 与 `TestNoSkinChecksInApp` 覆盖。

**回退**：注册表是新增包，app 侧只换调用点。

**将来**：外部 `skins/<id>/skin.json`、资源校验、`apiVersion`、导入导出留到引擎稳定后单独立项；本期不做，避免一上来就背兼容包袱。

### F 收尾与防回退

**已落地（2026-12-06）**

- 删 `milkTheme`、`skinLabel` 与常驻 `a.pal`。需要「是否自绘表面」的地方改问 `Skin.PaintsSurfaces()`（即 `!KeepsMaterial`）；空态图案改问 `Skin.Artwork`；颜色每帧从 `a.palette(c)` 取，手机抽屉不再临时改缓存。设置页的皮肤名直接读 `a.skinOf().Name`。
- `settings.json` 字段名不变：值从 `"system"` 改成皮肤 id，`"system"/""/"native"` 都是 `native` 的别名，旧配置零迁移。
- 新增 `TestNoSkinChecksInApp`：扫描 `internal/app` 的非测试 Go 文件，`milkTheme`、`skinLabel`、`"milk"` 出现即失败。AGENTS.md 的「How」加了同一条约定。
- `TestSkinPackageIsolation` 没有单写：skin 包若 import app 会形成编译期循环，`go build` 已经挡住，写一个跑 `go list` 的测试只是重复编译器。

**完成定义**：`grep -rn 'milkTheme\|skinLabel' internal/app` 为 0；`grep -rn '"milk"' internal/app` 只出现在测试里。两项都满足，测试仍用真实 id 点选皮肤。

### P0 —— 令牌 v2（2026-12-06）

**目的**：令牌不止是颜色，还是一套设计语言里所有可换的语义角色；皮肤只补数据，`Apply` 负责把每个角色写进 `ui.Theme`。

**已落地**

- `skin.Tokens` 从 16 个字段扩到 28 个：20 个颜色（原有 13 个 + `Danger`、`Warning`、`Success`、`Inverse`、`InverseText`、`Scrim`、`Scrollbar`）、`HoverAlpha`/`PressAlpha` 两个状态层透明度、`Radius`/`Spacing`/`FocusRingWidth`/`FocusRingOffset`/`ScrollbarWidth` 五个度量，以及 `Dark`。`Hairline` 继续承担 outline，`CardShade` 继续承担阴影，不再增加重复字段。
- `Apply` 写 25 个 `ui.Theme` 字段：原有 14 个，加 `Danger`、`Warning`、`Success`、`Inverse`、`InverseText`、`Scrollbar` 六个颜色，以及 `ScrollbarWidth`、`Radius`、`Spacing`、`FocusRingWidth`、`FocusRingOffset` 五个度量。`Tint` 仍只改 accent 组，平台材质不被整块覆盖。
- 原生皮肤取 MyGo 默认同值（Danger `#dc2626/#ef4444`、Warning `#d97706/#f59e0b`、Success `#16a34a/#22c55e`、Scrollbar `rgba(0,0,0,.32)`/`rgba(255,255,255,.35)`，半径 6、间距 4、焦点环 2/1、滚动条 6）；奶蛙皮肤给暖色语义值（Danger `#b4432f/#e4775f`、Warning `#a86b12/#d9a441`、Success `#526c3c/#b6cf91`），滚动条由 `Muted` 派生。
- 契约测试 `TestTokensApplyPaintsTheme`：给每个令牌填互不相同的值，逐项断言 `Apply` 后对应的 `ui.Theme` 字段；新增角色若忘写会直接失败。它测的是映射，不测默认值。
- `internal/app` 里可语义化的错误色改读 `Danger`（字幕模型下载失败，在深色卡片上向白色提亮以保证可读）；二维码墨色、macOS 窗口交通灯、深色封面上的白字等固定色保留常量，因为它们不属于皮肤语义。

**验收**：`scripts/with-mygo-fix.sh go test ./internal/... -count=1` 全绿（app 144.771s、skin 0.512s、classic 0.496s）；17 个视觉测试、144 张帧与基线 `bedf832` 逐像素一致（PNG 字节不同来自编码元数据，PIL 比较所有像素差为 0）。

### P0 —— 命令与回执（2026-12-06）

**目的**：动作不只是一次调用，还能说「正在做」「失败了」「怎么撤回」。皮肤读状态自己画，app 只管执行与记账。

**已落地**

- `scene.Command{Action, Pending, Error}`：一个可能要等、可能失败的动作。`scene.Like.Toggle` 与 `PodcastHeader.Subscribe` 从 `Action` 升级为 `Command`；`Like.Valid` / `Command.Valid` 仍按内部 `Action` 判断。
- `scene.Receipt{Action, Pending, Error, Undo}`：`app.do` 的返回值，`skin.Env.Do` 随之改为 `func(scene.Action) scene.Receipt`。现有皮肤把返回值当语句丢弃也能编译，需要时再取。
- 喜欢：app 用 `liking map[likeKey]int` 计仍在路上的喜欢/取消，`likeErrs` 记失败；`likeOf` 把它们填进 `Toggle.Pending/Error`。同键并发点击不会让先回来的响应清掉后一次的状态。
- 订阅：`podcastData` 增加 `subErr`，`subscribing` 与 `subErr` 填进 `Subscribe.Pending/Error`；失败时按钮转 `Danger`，重试时清空。
- classic 的 `likeHeart` 在 pending 时降到 55% 不透明度，失败时用 `Tokens.Danger`；播客订阅胶囊同样处理。点击仍可继续，不锁输入。
- `do` 对 `ToggleLike` 与 `Subscribe` 返回 `Undo`（反向的同一个动作）。队列删除还没有恢复接口，先不返回撤销；等 `player` 能按条目恢复时再补。
- 不变量测试 `TestLikeCommandCarriesItsState`：命令回执带 pending 与 undo；心跳状态能读到命令；失败写入 error；两次并发喜欢只由最后一个结束清掉。

**验收**：`scripts/with-mygo-fix.sh go test ./internal/... -count=1` 全绿（app 119.915s）；17 个视觉测试、144 张帧与基线 `bedf832` 逐像素一致。

### P1 —— 集合页已迁（2026-12-06）

**目的**：桌面剩下的五个集合页不再由 app 拼布局；app 只组当天、歌手、专辑、歌单与 FM 的状态，皮肤决定页头、列表、网格与按钮怎么摆。

**已落地**

- 契约：`skin.Pages` 增 `Daily`、`FM`、`Artist`、`Album`、`Playlist` 五个槽；`MergePages` 与 `skin_contract_test.go` 覆盖。至此 13 个桌面内容页全部由 `Pages` 决定，`Pages.Desktop` 仍只管外壳。
- 场景：`scene.Daily{Title, Now, Picture, Meta, Songs, Play, Shuffle}`；`scene.Artist{Kind, Title, Picture, Round, Meta, Description, Play, Shuffle, Follow, Followed, Tabs, Active, TabTitle, SongsShown, Songs, AlbumsShown, AlbumsLoading, Albums, AlbumsEmpty, Error, Retry}`；`scene.Album{Kind, Title, Picture, Artists, Meta, Description, Songs, Play}`；`scene.Playlist{Kind, Title, Picture, Meta, Description, Songs, Play, Shuffle, Savable, Saved, Save, Heart, HeartOn, HeartStarting, HeartAction, Editable, Rename, Delete}`；`scene.FM{Title, Sub, Modes, Active, Label, Track, Starting, IdleTitle, IdleSub, Start, Heart}` 与 `scene.FMTrack{ID, Title, Artists, Album, Picture, Next, NextID, HasNext, Liked, Playing, Loading, Err, Trash, Toggle, NextOne}`；`scene.HeartCard{On, Enabled, Starting, Start, Exit}`。
- 页面：`classic/daily.go` 复刻日期封面、推荐理由与「播放全部/随机播放」，歌曲走虚拟列表；`classic/album.go`、`classic/playlist.go` 用 `Style.Collection` 画封面与 credits，播放、随机、收藏、更多菜单与删除确认保持原样；`classic/artist.go` 画艺人页头、四个页签、歌曲列表或 156 宽的专辑网格；`classic/fm.go` 画 232+200 的倾斜封面、30/800 标题、艺人—专辑行、垃圾桶/红心/播放/下一首与心动卡。五页都把页头作为列表第 0 行，保留 `Page.List` 虚拟化、`UnderBars`、骨架、空态与页脚；没有新增 `Style` 槽，现有 `Collection`、`TrackRow`、`Segmented`、`AlbumCard` 足够。
- app：`ui_daily.go`、`ui_radio.go`、`ui_artist.go`、`ui_album.go`、`ui_pages.go` 只组场景并调用 `a.pages().Daily/FM/Artist/Album/Playlist`；加载、分页、播放队列与路由仍留 app。FM 的模式切换发 `PickFM`，开始与跳过发 `StartFM` / `TrashFM`；艺人页签发 `PickArtistTab`。
- 兼容：`PickArtistTab` 不再清空 `a.trackList`，与旧版一致；列表只在路由变化时由 `ui_main.go:377` 重置，同一艺人的页签切换保留原来的滚动位置。
- FM 的两个像素细节：空闲卡片没有封面时也要画红紫渐变，否则只剩底色；渐变只在 `e.Backdrop` 存在且封面非空时取，默认值从 `1` 改为 `0`。封面过渡的节点 key 用 `FMTrack.ID` 与 `NextID`，否则换歌时前后两张会错位。
- 验收：本批 22 张桌面帧与基线逐字节一致（含 FM 空闲与播放态）；手机 23 张只有已知的 `phone-np-comments` 骨架 shimmer 差异。`TestFMDesktopModes` 覆盖 FM 模式切换；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 全绿（app 98.822s）；`TestPagesMergeEveryPage` 覆盖新槽。

### P1 —— 覆盖层与平台能力已迁（2026-12-06）

**目的**：对话框、弹出菜单与 toast 不再各自在 app 里写遮罩、阴影与进出动画；窗口的标题栏、按钮与手机安全区也不再由 `runtime.GOOS` 直接分叉。

**已落地**

- 契约：`skin.Style` 增 `Dialog func(*Env, Dialog)`、`Popover func(*Env, Popover)`、`Toast func(*Env)`，`Merge` 逐槽继承，`TestStyleMergesEveryPart` 覆盖。`skin.Dialog{Key, Open, Label, Width, Radius, Gap, Padding, Center, Content}` 与 `skin.Popover{Key, Open, Anchor, Label, Width, Content}` 只带开关和内容，皮肤决定外观与位置；`Edges` 管内边距，零值时用经典默认。`Dialog/Popover` 直接画在窗口 overlay 上，不返回元素，与 `PhoneSheet` 一致。
- classic：`internal/skin/classic/overlay.go` 画 `ui.DialogBase` 的遮罩与面板、`ui.PopoverBase` 的锚定面板，以及 `ui.ToastViewportBase` 的整批 toast。对话框沿用原来的 340/360/380 宽、圆角、阴影与 0.94 到 0.96 的缩放；遮罩改读 `Tokens.Scrim`，面板读 `Tokens.BG/Hairline`，弹出菜单读 `Tokens.Sheet/Hairline`，toast 读 `Tokens.Inverse/InverseText`。toast 只做 200ms 淡出，时间、文本和关闭仍由 app 与 MyGo 管。
- app：登录、歌单命名、删除歌单、版本提示四个对话框改调 `a.styleOf().Dialog(a.env(c), ...)`；账户菜单改调 `a.styleOf().Popover(...)`；`toastLayer(c)` 统一把 `a.toast` 交给 `c.Toast`，再让皮肤画整批 toast。`Style.Toast` 为 nil 时保留 MyGo 自带外观。
- 平台能力：`internal/skin/platform.go` 定义 `PlatformTraits{SystemTitleBar, WindowButtons, TitleBarEdge, SafeArea, CommandKey}` 与 `Env.Traits`；`Env.SafeArea()` 在没有安全区的平台返回零。`ui_skin.go` 的 `traits()` 只在一处把手机与 `runtime.GOOS` 翻成能力：手机 `SafeArea`，macOS `SystemTitleBar/TitleBarEdge/CommandKey`，其余桌面 `WindowButtons`。`ui_main.go` 的顶栏与快捷键、`ui_window_controls.go` 的自绘按钮、`app.go` 的 `HideWindowButtons` 都改问这些能力。
- 边界：托盘、系统媒体、刘海与原生菜单仍是平台集成，继续留在平台文件，不进 `Skin`；`ui_settings_body.go` 中 macOS 专属的设置项也仍按系统判断，因为它们描述的是系统功能，不是页面布局。

**验收**：`TestStyleMergesEveryPart` 的三个新槽非 nil；`TestAccountMenu`、`TestAccountMenuOpensOwnPage`、`TestAutoCheckAsksAboutNewRelease`、`TestRemindLaterWaitsADay` 与歌单编辑测试通过；桌面 22 张帧与基线逐字节一致，手机 23 张本次也逐字节一致（`phone-np-comments` 的骨架 shimmer 跟真实时钟，换一个时刻会有相位差）；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 全绿（app 95.481s）。账户菜单的浅色/深色帧另行目检，面板随皮肤取 `Sheet` 色。

### P2 —— Material 角色、elevation、能力协商与 Surface（2026-12-06）

**目的**：颜色不再只有 classic 的十三个别名，而是一套可被 Material / Liquid Glass 皮肤直接填写的语义角色；旧皮肤不用改一个字段。

**已落地**

- 契约：`skin.Roles` 26 个角色 —— primary / on-primary / primary-container / on-primary-container、secondary、tertiary、error 四组，surface / on-surface、surface-variant / on-surface-variant、outline / outline-variant、inverse-surface / inverse-on-surface、scrim、surface-tint。`skin.Tokens` 增 `Roles` 与 `Elevation [6]float32`。
- 双向解析：`Tokens.Resolve()` 让角色与 legacy 字段互为别名。角色有值就写回 `Accent/BG/Text/Danger/...`，只有 legacy 有值就把角色补齐；容器色、on-error、surface tint、faint/hairline/hover/press/scrollbar 在缺省时按现有色板派生。`Skin.Tokens`、`Apply`、`Tint` 都先 Resolve，因此视图拿到的是完整色板。
- elevation：`Elevation` 是每一级 surface tint 的强度，默认 `{0, .05, .08, .11, .12, .14}`；`Tokens.SurfaceAt(level)` 返回 `BG` 混 `Roles.SurfaceTint` 后的表面色，0 级仍是页面本身，超过 5 级夹到 5 级。
- 兼容：classic 继续读 legacy 字段，新皮肤可以只写 `Roles`；两边都写时角色优先。原有 native / milk 的令牌一个没改，解析后 legacy 值不变。
- 能力协商：`skin.Capabilities` 让皮肤声明材质链（`Blurred → Translucent → Solid`，最强在前）、是否跟随桌面强调色、以及字体族偏好；`Skin.Abilities(PlatformCapabilities)` 取第一个平台能画的材质和第一个平台已有的字体。`Skin.Capabilities` 为空时沿用平台材质、不取强调色、不改字体。
- 平台侧：`internal/app/ui_skin.go` 的 `abilities()` 从 `Context.Preferences()` 与 `Context.Vibrancy()` 得出平台材质（减弱透明→Solid、有 vibrancy→Blurred、否则 Translucent），强调色来自系统偏好；只有皮肤声明了字体时才惰性读一次 `ui.FontFamilies()`。结果挂在 `Env.Abilities`，样式不必再问平台。
- 材质 primitive：`skin.Surface{Fill, Blur, Mask, Grain, GrainColor, Border, BorderWidth, Shadow, Inner}`。`PaintMaterial` 把 `Blur` 直接交给 `glass.Blur`，再按透明度画 `Fill` 与确定性的 `Grain`；`Apply` 把材质、边框、外阴影与内阴影挂到元素上，元素自己的 `Radius` 要先设好。grain 按 4 DIP 步长、18% 的格子落点，哈希只由坐标决定，换帧不移动；未给 `GrainColor` 时浅色用黑 4.5%、深色用白 6%。`skin.Material` 仍是能力枚举，`Surface` 才是画出来的材质。
- 接入：`internal/skin/classic/wall.go` 的 `wall-frost` 与 `wall-foot` 从 `glass.Blur` 改成 `Material(skin.Surface{Blur: 16/14, Mask: ...})`；`player.go` 的 `glass.ScrollEdge` 保持原生，因为它是滚动边缘而不是可组合材质。
- 测试：`TestSurfacePaintsFillAndBorder` 检查填充与边框像素，`TestSurfaceDrawsGrain` 检查 grain 落点且两次渲染一致；`TestWallFrames` 现在用 `TesterOptions{Now: wallTestNow}` 固定测试时钟，墙行摆动不再随运行时刻变相位，4 张墙帧与 HEAD（`glass.Blur`）逐字节一致。角色/能力测试仍为 `TestRolesResolveFromLegacy`、`TestRolesFillLegacyTokens`、`TestRoleOverridesLegacyAlias`、`TestSurfaceElevationTints`、`TestAbilitiesFallBackThroughMaterials`、`TestAbilitiesTakeAccentAndFont`；全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 98.180s，skin 0.506s），`go build ./...` 与 `git diff --check` 通过。

- 排版：`skin.TypeScale{Family, Display, Title, Headline, Body, Label, Caption}` 与 `skin.TextStyle{Size, Weight, LetterSpacing, LineHeight}`。零字段从调用点的 fallback 继承，`TypeScale.Apply` 先写 family 再套角色；`Skin.Type` 挂到 `Env.Type`，`paintTheme` 只在 family 非空时写 `Theme.Font`；没写 family 时，`applyAbilitiesFont` 把能力协商出的 `Abilities.Font` 写进主题。classic 的 heading、section、card、track 改用角色，fallback 是原来的 12/600/0.4、d.Size/700/-0.6 等，零 Type 时逐像素不变。
- 图标：`Skin.Icons map[Icon]*ui.SVG`，app 的 `iconFor` 先查皮肤再落回 `appIcon`；没声明的图标继续用 app 的 33 个 SVG。设置页的 `Skin.Icon` 仍是预览图，两者不混。
- 形状：`skin.Shape{Radius, Cut}`。`Radius` 换掉部件自己的圆角，`Cut` 是短边比例（0 到 0.5），有 Cut 时用 `ui.Path` 画直切角，否则仍走 `FillRadii`。`Skin.Shape` 挂到 `Env.Shape`，classic 的手机 section 胶囊与播放盘改走 `shapeBox`；两者同时设置时 Cut 优先。
- 动效：`skin.Motion{Hover, Press, Overlay, Page *ui.Animation}`，nil 保持 classic，`HoverOr` / `PressOr` / `OverlayOr` / `PageOr` 取回退；`Skin.Motion` 挂到 `Env.Motion`。classic 的导航/播放键/卡片/单曲行的悬停与按压、dialog/popover、手机设置页转场已接入；`Page` 也服务 `ElementTransition.Match` 的共享元素（classic 目前没有 Match 消费者）。`ReduceMotion` 交给 MyGo：位置、大小、缩放直接到位，颜色与淡入仍动，皮肤不重复维护开关。
- 手机强调色：`tokens()` 在 phone + KeepsMaterial 时同时写 `Roles.Primary/OnPrimary`，否则 `Tokens.Apply` 写角色时会用 native 的红色盖掉系统强调色；`TestPhoneNativeKeepsPlatformAccent` 守住。
- 布局：`skin.Page.Narrow` 由 app 按页面内容宽度算（扣掉侧栏与左右 padding 后小于 520 DIP），`Env.Columns` 在窄页固定返回 1，桌面页的多列栅格自然折成一列；app 自己的 `columns` 用同一规则。`Page` 原有的 Top/Bottom/Side/Pad/Inset、`Shell` 与 `Env.SafeArea` 仍由 app 提供，页面用 `e.Columns` 而不自己算窗口。1200×800 下 Narrow 为 false，71 张帧零差异。`skin.Flow` 与 `skin.Arrangement` 把货架、栅格、列表做成显式选择：`Env.Arrange` 按 `FlowGrid` 折列、`FlowShelf` 保持一行、`FlowList` 堆成单列；classic 主页的区块改走 `FlowGrid`，1200×800 的 22 张桌面帧仍与基线逐字节一致。
- 无障碍：`Tokens.Focus` 是独立的焦点环颜色，透明时回落 `Muted`；`Apply` 写 `Theme.Focus`。`TestSkinFocusRingIsVisible` 守住 `FocusRingWidth > 0` 与焦点环对页面/Sheet 至少 3:1 的对比度。朗读标签与键盘路径由矩阵守住：每个皮肤的桌面主页、搜索结果、设置页与手机主页上，所有可聚焦控件都有非空名字；Tab 能落到第一个控件，下一次 Tab 前进，Shift+Tab 回到原处。焦点顺序仍沿用 MyGo 的阅读顺序，皮肤不重复造开关。
- 一致性套件：`TestSkinMatrixHome` 让注册表里的每个皮肤在 1200/600 宽、明暗两种外观下各画一次主页；`TestSkinMatrixEdges` 用一条很长的查询打开空搜索结果，覆盖空态与长文本；`TestSkinMatrixCatalog` 再跑搜索结果、歌手、专辑、用户、播客与播客列表六个目录页的明暗两套；`TestSkinMatrixPages` 补上榜单、日报、FM、播放列表、我的与设置窗口，`TestSkinMatrixPhoneRadio` 再跑手机电台，`TestSkinMatrixPhoneSettings` 补手机设置页。帧只有少于三种采样色就失败；设 `NM_FRAMES` 时存成 `matrix-*`。逐槽位由 `TestStyleMergesEveryPart` 覆盖全部 40 个非可选部件（`Brand` 可选）；页面的像素快照由这些矩阵负责。
- 测试：`TestTextStyleFillsFallback`、`TestTypeScaleAppliesFamily`、`TestTypeScaleRole`、`TestSkinIconsOverrideAndFallBack`、`TestPhoneNativeKeepsPlatformAccent`、`TestShapeChamfersCorners`、`TestShapeRadiusFallbacks`、`TestMotionFallsBack`、`TestColumnsFoldsWhenNarrow`、`TestNarrowWindowFoldsToAColumn`、`TestFocusFallsBackToMuted`、`TestSkinFocusRingIsVisible`、`TestArrangeFlows`、`TestSkinMatrixHome`、`TestSkinMatrixEdges`、`TestSkinMatrixCatalog`、`TestSkinMatrixPages`、`TestSkinMatrixPhoneRadio`、`TestSkinMatrixPhoneSettings`、`TestSkinMatrixAccessibility`、`TestSkinMatrixKeyboard`、`TestSkinMatrixPhoneAccessibility`、`TestStyleMergesEveryPart`、`TestTokensOnlySkinFallsBackToClassic`；排版阶段桌面 48 张帧与 HEAD 逐像素一致，手机 23 张只有 `phone-np-comments` 的骨架 shimmer 相位差；形状、动效、布局与焦点令牌接入后重渲染 71 张，全部与 HEAD 逐像素一致。全量 `scripts/with-mygo-fix.sh go test ./internal/... -count=1` 通过（app 106.321s，skin 0.487s，classic 0.440s），`go build ./...` 与 `git diff --check` 通过。

**没做**：角色还没有被 classic 的 325 处颜色读取替换；那是 P3 参考皮肤自己的样式工作，不在 P2 的契约里。逐槽位的像素级快照属于 P3 参考皮肤的视觉验收，P2 只守住槽位非 nil 与页面快照；classic 其余文本与形状接入可以继续渐进迁移。

## 测试与不变量

现有测试保留原名与语义，没有为「注册表」另造一套同义测试：

- `TestDesktopThemeSelection`：换皮肤重涂两个窗口，不改外观、不动队列与进度。
- `TestDesktopThemeAppearance`：外观与皮肤两轴独立；皮肤对浅色深色各有一套令牌。
- `TestDesktopThemeControls`：两种皮肤下收藏、播放键、空格键行为一致。
- `TestDesktopMilkFrames`：`NM_FRAMES` 出桌面的皮肤帧，供人工比对。
- `TestDesktopThemeIdleFrameBudget`：两种皮肤空闲都不多要帧（perf_test.go:434-455）。
- `TestMilkThemeSelection`：手机切皮肤持久化，且不碰播放与外观轴。
- 墙帧的确定性：墙行摆动读 `Context.Now()`，所以 `wallApp` 用 `ui.TesterOptions{Now: wallTestNow}` 固定测试时钟；否则同一份代码每次运行都会落在不同摆动相位，帧不能逐字节比较。其它帧测试仍从系统时间起步，评论骨架 shimmer 之类的相位差要在比对时单独排除。

契约测试（`internal/skin/skin_contract_test.go`）：`TestSkinTextContrast`（每个皮肤明暗两套的正文 / 次要文字 / Sheet / Accent 上文字对比度）、`TestStyleMergesEveryPart`（Merge 之后 40 个非可选样式部件都非 nil，含 `Menu`、`Scrubber`、`PlayerVolume`、`NowPlayingVolume`、`SettingsBody`、`PhoneSheet`；品牌行可选）、`TestPagesMergeEveryPage`（MergePages 之后每个场景渲染器都非 nil）、`TestTokensOnlySkinFallsBackToClassic`（只有令牌的新皮肤仍拿到 classic 的部件、页面与外壳，证明新设计语言可以只改自己的包）。`TestStyleMergesEveryPart` 在 C1 顺手修过一次：把 typed nil 函数装进 `map[string]any` 后接口本身不是 nil，旧写法永远不会报错，现在逐项比较 `f == nil`。

防回退：`TestNoSkinChecksInApp` 已落地，扫描 `internal/app` 的非测试 Go 文件，`milkTheme`、`skinLabel`、`"milk"` 出现即失败。`TestSkinContract` 没有单写：每个页面的空态、加载态与缺封面已由各自的 UI 测试覆盖，再写一个跑空场景的测试只会重复；`TestSkinPackageIsolation` 也交给编译器，skin 包 import app 会直接形成循环。

## 兼容与数据

- `desktopTheme` / `mobileTheme` 两个 JSON 字段保留，语义从「milk 或 system」放宽成「皮肤 id」。
- `appearance`（system/light/dark）不动，仍是独立一轴。
- 皮肤 id 的合法值 = 注册表里的 id；未知 id 回退 `native`，不回写配置，不弹横幅。
- 灵动岛（internal/island/render.go:18-21）先接 `Theme.Island` 取色，不动窗口结构。
- 窗口底色（app.go:319、ui_settings.go:38）改成 `Theme.WindowBackground()`，让奶蛙皮肤的窗边不再露白。

## 风险与对策

| 风险 | 对策 |
|---|---|
| 场景化后行为漂移 | 行为只走 Action；每批页面跑原有交互测试 |
| 皮肤删掉 label，测试找不到元素 | 契约测试断言必需 label；AGENTS.md 已要求按 label 找元素 |
| 布局自由度换来各自造轮子 | `classic` 提供全部默认实现，皮肤覆盖而非重写 |
| 每帧合并令牌拖慢 | 按（id、明暗、平台、knob 哈希）缓存，帧内只拷贝 |
| 迁完仍有硬编码色 | A 期的 grep 测试常驻，白名单只留窗口骨架 |
| 两套手机布局分叉 | `classic/phone` 只写容器，卡片与行调 `Style`；契约测试对两套手机布局都跑 |

## 决策记录（2026-12-05）

| 议题 | 结论 | 影响 |
|---|---|---|
| 手机上的「原生」 | 补一套 `classic.Phone`，不借用 milk 布局 | D 期多 250-350 行；手机上有两套真布局 |
| 场景化节奏 | 按页拆四个 commit，C1-C4 各自验收回退 | C 期按批次落 commit |
| 用户数据皮肤 | 本期不做，只用开发者随包提供的皮肤 | E 期收窄成注册表与切换；外部 skin.json 留待将来 |

`classic.Phone` 的理由：手机是主入口。如果「原生」在手机上借用 milk 布局，切到原生还在看蛙形播放键和问候语 —— 那皮肤系统在手机上就是假的。多一套布局的维护成本用共享 `Style` 与 `Block` 默认实现压住，容器层各写各的。

数据皮肤暂缓的理由：文案与资源归属还没定；先让内置皮肤的契约稳定，`apiVersion` 与资源校验等引擎成型后再立项。

## 进度

- [x] A 令牌化 —— skin 包 + 令牌落地（2026-12-05）
- [x] B 样式集 —— Section、PlayButton、PlaylistCard、ChartCard、Brand、Search、Nav、Heading 已迁；TrackRow 与按钮族有意留下，等 C 期场景需要（2026-12-05）
- [x] 皮肤契约测试 —— 对比度与 Merge 完整性（2026-12-05，提前于 F 期）
- [x] C1 home —— 桌面首页（scene.Home + classic/home.go + ui_scene.go）；手机首页留 D，daily 卡与骨架留 C2（2026-12-05）
- [x] C2 playlist / album / artist / daily / charts —— charts、TrackRow、集合页页头与手机列表标题已迁（2026-12-05）；列表容器与骨架仍留 app
- [x] C3 search / podcasts / mine / user / settings —— 分段控件、艺人卡、专辑卡、用户行、播客行、空态、播客列表页、播客页、用户页、搜索页结果区与单曲列表、我的页、设置页均已迁（2026-12-05）；列表容器契约落在 `Page.List` + `Env.TrackLike/TrackMenu`
- [x] C4 nowplaying / player bar / queue / lyrics / stage / wall（2026-12-06）
- [x] D 手机布局入引擎（手机外壳、首页、Now Playing、底部 sheet、封面页与歌词页入口均已迁；歌词滚动体仍由 app 提供）（2026-12-06）
- [x] E 注册表与设置页切换（2026-12-06）
- [x] F 收尾与防回退（2026-12-06）
- [x] P1 集合页 —— Daily / Album / Playlist / Artist / FM 进 `Pages`，13 个桌面内容页全部由皮肤决定（2026-12-06）
- [x] P1 覆盖层与平台能力 —— Dialog / Popover / Toast 进 `Style`；标题栏、窗口按钮、安全区与快捷键键位进 `PlatformTraits`（2026-12-06）