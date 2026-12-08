# 音源引擎设计（第一阶段：盘点与接口）

本文只讨论抽象设计和迁移路径，不改变现有业务代码。类型骨架在
`internal/source/source.go` 与 `internal/source/model.go`，目前还没有
接入调用方。

## 0. 结论先行

- 项目不是 TypeScript 前端，而是 **Go 1.27.3 + MyGo v0.11.1** 原生界面
  应用；`package.json` 只管理 `website/` 工作区，应用本身没有 Electron、
  Tauri 或 WebView 业务代码。音源类型应落在 Go 的 `internal/source`，
  不是 `src/types/source.ts`。
- 当前网易云不是“一个 provider 文件”，而是渗透在 **51 个生产文件**里：
  `internal/app` 39 个、`internal/player` 11 个、`internal/lyricsource`
  1 个。共出现 **405 次 `netease.*` 引用**（app 305 次、player 99 次、
  lyricsource 1 次）。
- 网易云包本身有 12 个生产文件、约 3,046 行（非空 2,838 行）。其中既有
  网络层，也有领域模型、播放地址、登录、歌单、播客、评论和推荐。
- 目前已经有两条“局部音源抽象”：`internal/unlock` 的播放补源
  （酷我/YouTube）和 `internal/lyricsource` 的歌词补源（网易云/QQ）。
  它们证明了 provider 模式可行，但都只覆盖播放或歌词，不覆盖目录与
  登录态。
- 目录采用 **“当前音源”模型**：首页、推荐、榜单、我的音乐都在激活源
  内工作。搜索是例外，并发查询所有已启用且支持搜索的源，按源分组展示，
  不做跨源去重。播放按曲目自己的 `Ref.Source` 取流，不跟随激活源。

## 1. 现状盘点

### 1.1 技术栈与构建形态

| 项 | 事实 | 位置 |
| --- | --- | --- |
| 语言 / 运行时 | Go 1.27.3，MyGo 原生 UI，无 WebView | `go.mod:3-9`、`mygo.json:22-29` |
| UI 框架 | `github.com/egoist/mygo/ui`，桌面与手机会话共用 `app` 状态 | `internal/app/app.go:8-16`、`internal/app/app.go:49-192` |
| 应用配置 | MyGo 的 `mygo.json`，包含 macOS/Android/Linux 打包参数 | `mygo.json:1-31` |
| 前端工作区 | `package.json` 只有 `website` 工作区，不承载客户端业务 | `package.json:1-13` |
| 音频解码 | MP3/FLAC/M4A 解码与播放器内下载，不依赖 ffmpeg/yt-dlp | `internal/player/stream.go:24-66`、`internal/player/m4a_desktop.go`、`internal/player/m4a_android.go` |
| 本地存储 | 会话、设置、歌曲缓存分别在用户数据目录和缓存目录 | `internal/app/session.go:13-25`、`internal/app/settings.go:144-150`、`internal/app/cache.go:14-22` |

因此，本文中的“类型文件”用 Go 包表达；如果未来需要给官网或外部工具
生成 JSON Schema，再由 Go 类型导出，而不是反过来让客户端依赖 TS 类型。

### 1.2 音源边界总览

```text
app (39 files)
  ├─ 页面/状态直接使用 netease.Track / Playlist / Profile / SearchType
  ├─ 页面直接调用 netease.SearchPage / PlaylistDetail / ...
  └─ player (11 files)
        ├─ 直接持有 netease.Track / netease.Stream
        ├─ SongURLOnceContext + SongURLStatusError / RetryError
        ├─ unlock.FindContext ── 酷我 / YouTube 取流补源
        └─ Cache 以 netease int64 ID + level 命名

lyricsource (1 file)
  ├─ netease.LyricsContext
  └─ QQ 音乐歌词 provider
```

`internal/netease` 内部又分成网络层、领域 API、模型和错误类型，但包边界
没有把“音源能力”与“网易云实现”分开。

其余生产包（`androidmedia`、`skin`、`scene`、`analysis`、`loudness`、
`unlock`、`youtube`、`speech`、`island`、`artcolor`、`lyrics`）不直接
import 网易云包；它们是播放器的下游消费者或独立工具。直接依赖集中在
app、player 和 lyricsource 三处。

### 1.3 网络层

#### 基础请求与 Cookie

| 能力 | 位置与行为 |
| --- | --- |
| API 根地址 | `https://music.163.com`，见 `internal/netease/netease.go:20` |
| User-Agent | 固定桌面 Safari UA，见 `internal/netease/netease.go:22` |
| HTTP 客户端 | 全局 `http.Client`，20 秒超时，见 `internal/netease/netease.go:24` |
| GET/POST/解码 | `get`/`getContext`/`post`/`do` 统一加 UA、Referer，解析 `code` 非 200 为错误，见 `internal/netease/netease.go:174-223` |
| Cookie jar | `net/http/cookiejar` 初始化，见 `internal/netease/auth.go:69-73` |
| 会话持久化 | 正式构建写入系统凭据存储 `netease-session`；开发构建写用户目录文件，见 `internal/netease/auth.go:24-67` |
| 恢复/保存/清除 | `RestoreSession`/`SaveSession`/`ClearSession`，只保留 `MUSIC_U` 和 `__csrf`，见 `internal/netease/auth.go:75-114` |

注意：`get` 直接使用 `context.Background()`（`internal/netease/netease.go:174-176`），
`post` 也没有 context 参数（`internal/netease/netease.go:190-197`）。这意味着
当前大部分目录请求是不可取消的；只有取播放地址和歌词有 context 变体。
新接口必须把所有目录请求也纳入 `context.Context`。

#### EAPI（加密 + 客户端身份）

- 常量与客户端标识：`internal/netease/eapi.go:30-42`。
- 设备 ID：首次生成 52 位十六进制并写入用户目录，见
  `internal/netease/eapi.go:44-76`。
- 请求头：`deviceId`、`os`、`appver`、`versioncode`、`requestId` 等；
  从 cookie jar 取 `MUSIC_U`、`NMTID`、`__csrf` 注入 header，
  见 `internal/netease/eapi.go:85-107`。
- 加密：路径 + JSON + MD5 摘要，AES-128-ECB，见
  `internal/netease/eapi.go:181-200`。
- 响应：保留 set-cookie 到站点 jar，再按 HTTP 状态和 JSON 解码，
  见 `internal/netease/eapi.go:126-161`。

EAPI 被用于登录、用户歌单、喜欢、最近播放、每日推荐、歌曲详情、歌词 YRC、
私人 FM、心动模式、播客喜欢等。

#### WEAPI（EAPI 的兜底）

- 固定 key/IV/模数：`internal/netease/weapi.go:19-26`。
- 只在取流 EAPI 返回 `-460` 时尝试一次 WEAPI，见
  `internal/netease/song_url.go:37-56`。
- AES-CBC 双重加密 + RSA，见 `internal/netease/weapi.go:67-84`。

#### 图片 CDN 与代理/中转

- `Sized` 只把图片 URL 改成 HTTPS 并追加 `?param=NxN`，见
  `internal/netease/netease.go:562-568`。
- `Fetch` 直接 GET 图片/资源，带网易云 UA，见
  `internal/netease/netease.go:571-585`。
- 代码中没有可配置的 API 代理、中转 base URL 或反向代理层。播放下载
  也只使用 URL + 固定 UA，见 `internal/player/stream.go:112-137`。

### 1.4 领域能力

下表按用户要求逐项列出。行号均为当前生产代码。

| 能力 | 当前实现 | 位置 |
| --- | --- | --- |
| 搜索单曲/专辑/歌手/歌单/用户/播客 | `SearchPage` 一次查一种类型，`SearchResult` 把六类结果放在同一结构 | `internal/netease/catalog.go:9-70` |
| 综合搜索 | 客户端用 `SearchKind` 为空时并发拉前几种类型；不是网易云单次综合接口 | `internal/app/ui_search.go:15-65`、`internal/app/ui_phone_search.go:130-270` |
| 搜索建议 | `SearchSuggest` 返回单曲/歌手/专辑/歌单建议 | `internal/netease/search_suggest.go:7-42` |
| 歌曲详情 | `SongDetails` 通过 EAPI 批量 400 首，带 `privileges` | `internal/netease/netease.go:331-359` |
| 播放地址 | `SongURLOnceContext` 单次 2 秒；`SongURLContext` 最多 5 次、总 10 秒；EAPI 失败 `-460` 时 WEAPI 一次 | `internal/netease/song_url.go:37-107` |
| 音质 | `Levels = standard/higher/exhigh/lossless/hires`；FLAC 仅 lossless/hires；实际 level 可能低于请求 | `internal/netease/netease.go:437-488` |
| 歌词 | LRC + 翻译 + YRC，两路并行请求，任一成功即可用 | `internal/netease/netease.go:497-560` |
| 专辑 | 专辑详情与歌曲；歌手专辑分页 | `internal/netease/catalog.go:76-115` |
| 歌手 | 歌手详情 + 50 首热门；最新歌曲；事件；关注/取关 | `internal/netease/netease.go:363-413`、`internal/netease/subscriptions.go:18-64`、`internal/netease/artist_events.go:78-96` |
| 歌单 | 详情最多 1000 首，缺的曲目按 `trackIds` 补；用户歌单；创建/改名/增删/删除/收藏 | `internal/netease/netease.go:291-329`、`internal/netease/auth.go:177-215`、`internal/netease/playlist.go:15-107` |
| 排行榜 | `Charts` 返回榜单及卡片前几首预览 | `internal/netease/netease.go:271-289` |
| 推荐歌单 | 首页精选、登录后的每日推荐歌单 | `internal/netease/netease.go:225-232`、`internal/netease/auth.go:198-215` |
| 每日推荐歌曲 | `DailySongs`，再补歌曲详情权限 | `internal/netease/netease.go:234-269` |
| 私人 FM / 心动模式 | 三种 FM 模式、FM 不喜欢、心动模式 | `internal/netease/radio.go:9-88` |
| 播客 | 详情、节目分页、推荐、热门、订阅、节目喜欢 | `internal/netease/podcast.go:10-143`、`internal/netease/subscriptions.go:11-90` |
| 评论 | 热评 + 最新分页、评论点赞 | `internal/netease/radio.go:90-142` |
| 扫码登录 | 只实现二维码 key、轮询、确认、登出；没有手机号/密码登录 | `internal/netease/auth.go:131-175` |
| 播放上报/听歌打卡 | 适配器已实现 `PlaybackReporter`，走 `/weapi/feedback/weblog`；播放器尚无触发点，未接入 | `internal/netease/report.go`、`internal/source/netease/source.go` |
| MV | **未实现**。歌手动态里只标记“有 MV/视频”，界面明确显示不支持观看 | `internal/netease/artist_events.go:27-36`、`internal/app/ui_events.go:69` |
| 下载 | 没有独立“下载到本地”功能；只有播放缓存 | `internal/player/cache.go:25-30`、`internal/app/ui_settings_body.go:158-164` |

### 1.5 数据模型与网易云绑定

当前模型集中在 `internal/netease`，并且直接被 app/player 引用：

| 模型 | 主要字段 | 绑定点 |
| --- | --- | --- |
| `Artist` | `ID`, `Name` | `internal/netease/netease.go:26-30` |
| `Album` | `ID`, `Name`, `PicURL json:"picUrl"` | `internal/netease/netease.go:31-36` |
| `Track` | `ID`, `Name`, `Artists json:"ar"`, `Album json:"al"`, `Duration json:"dt"`, `Fee`, `Alias json:"alia"`, `Privilege`, `ProgramID`, `PodcastID` | `internal/netease/netease.go:37-57` |
| `Privilege` | `St`（下架）、`Pl`（可播最高码率） | `internal/netease/netease.go:58-63` |
| `Playlist` | `coverImgUrl`/`picUrl`、`specialType`（喜欢歌单=5）、`privacy`、`subscribed`、`tracks`、`trackIds` | `internal/netease/netease.go:131-166` |
| `Stream` | `URL`, `Path`, `Size`, `Type`, `Level`, `Gain`, `Peak` | `internal/netease/netease.go:418-435` |
| `ArtistProfile` | `img1v1Url`/`picUrl`、`musicSize`、`albumSize`、`accountId`、热门歌曲 | `internal/netease/netease.go:363-376` |
| `AlbumProfile` | 嵌入 `Album`，`publishTime`、`size`、`songs` | `internal/netease/catalog.go:76-89` |
| `Profile` | `userId`, `nickname`, `avatarUrl` | `internal/netease/auth.go:116-120` |
| `Comment` | `commentId`, `user`, `content`, `time`, `likedCount`, `ipLocation`, `beReplied` | `internal/netease/radio.go:90-121` |
| `Podcast` | `id`, `name`, `picUrl`, `subed`, `programCount` | `internal/netease/podcast.go:10-26` |
| `Program` | `mainSong`、`duration`、`createTime` | `internal/netease/podcast.go:28-55` |
| `Event` | `eventTime`、`pics`、`info`，内容 JSON 字符串再解码 | `internal/netease/artist_events.go:9-73` |

强绑定不只体现在字段名：

- 所有 ID 都是 `int64`；路由 `route.id` 也是 `int64`
  （`internal/app/app.go:40-47`），app 状态里的 map 也以 `int64` 为键
  （`internal/app/app.go:71-107`）。
- 可播放判断直接读 `Privilege`/`Fee`：`Track.Playable` 和
  `Track.Unlockable`，见 `internal/netease/netease.go:86-109`。
- 评论线程名由 `Track.Thread()` 生成，见 `internal/netease/netease.go:124-130`。
- 条目网页地址由 `Track.URL()` 生成，见 `internal/netease/netease.go:115-122`。
- 封面尺寸由 `netease.Sized` 统一拼接，被 21 处生产代码调用。
- 播放会话 JSON 直接序列化 `[]netease.Track` 和 `[]netease.Stream`，
  见 `internal/player/player.go:1333-1348` 和
  `internal/player/cache.go:17-23`。

可选性也没有统一约定：`Track.Privilege` 是唯一显式可空的权限字段，
`Album` 却是值类型，空专辑和“没有专辑”无法区分；`Playlist.Tracks`
可能是部分曲目，剩下的只在 `TrackIDs` 里；`ProgramID`/`PodcastID` 用
0 表示“不是节目”；`ArtistProfile.Trans`、`BriefDesc`、`Stream.Gain`/
`Peak` 等字段用零值表示未知。统一模型用指针表示真正的可选对象
（`Album *Album`、`PodcastRef *Ref`），用 `Availability` 表示权限，
不再用 0/空字符串猜测语义。

### 1.6 播放链路

当前播放链路可以概括为：

```text
app/canPlay(t)
  -> player.PlayQueue / PlayRadio / Restore
  -> player.loadSkipping
  -> player.openOptionsContext
  -> player.openSourceContext
       -> Cache.lookupAudio
       -> sourceLookup.resolve
            -> netease.SongURLOnceContext
            -> unlock.FindContext (kuwo / youtube)
       -> Cache.download / Cache.openLocal
       -> openStream (mp3/flac/m4a)
```

关键位置：

| 环节 | 位置 | 说明 |
| --- | --- | --- |
| 播放器字段 | `internal/player/player.go:89-123` | `queue []netease.Track`、`track *netease.Track`、`info *netease.Stream` |
| 取流入口 | `internal/player/player.go:1236-1330` | 缓存命中、取源、下载、解码 |
| 取源轮转 | `internal/player/sources.go:34-170` | 网易云 → 酷我 → YouTube，最多 3 轮；`youtubeDown` 连续失败后停止询问 |
| 音质请求 | `internal/player/player.go:1236-1244` | `level` 字符串来自设置；取源结果实际 level 可能更低 |
| 实际音质复用 | `internal/player/player.go:1284-1289` | 取流返回的 level 再查缓存 |
| 缓存键 | `internal/player/cache.go:50-82`、`internal/player/cache.go:116-132` | `<int64 id>-<level>.<ext>`；YouTube 固定 `youtube` key |
| 音频下载 | `internal/player/stream.go:24-137` | 边下边播，固定 UA，HTTP 非 200 报错 |
| 失败与下架 | `internal/player/player.go:1137-1174` | `ErrUnavailable` 提示 VIP/需购买；非手动选歌自动跳过；网络错误不当作下架 |
| 补源错误语义 | `internal/player/sources.go:130-170` | 区分 `ErrUnavailable`、`ErrNotFound`、`ErrNoAAC`、临时网络失败 |

当前“音质降级”不是一条统一链：

- 网易云由服务端在请求的 level 以下返回实际 level，见
  `internal/netease/netease.go:454-488`。
- 缓存查询从请求档位向上找，见 `internal/player/cache.go:71-82`。
- 酷我只区分无损/有损，并在有损里按码率映射 `exhigh`/`higher`/`standard`，
  见 `internal/unlock/kuwo.go:138-153`。
- YouTube 固定返回 `higher` 与 M4A/AAC，见
  `internal/unlock/youtube_go.go:147`。

### 1.7 状态层与页面依赖

项目没有 Pinia/Zustand/Redux；状态就是 `app` 和 `player` 两个结构体。
这反而有利于迁移，但当前状态字段直接使用网易云类型：

- `app.profile *netease.Profile`、`mine/saved/recPlaylists []netease.Playlist`、
  `daily []netease.Track`、`featured/charts []netease.Playlist`、
  `playlists map[int64]*netease.Playlist`，
  见 `internal/app/app.go:71-107`。
- `route.kind netease.SearchType`，见 `internal/app/app.go:46`。
- `searchData.res netease.SearchResult`，见 `internal/app/ui_search.go:38-41`。
- `artistData.profile *netease.ArtistProfile`，见 `internal/app/ui_artist.go:85-98`。
- `albumData.album *netease.AlbumProfile`，见 `internal/app/ui_album.go:19-23`。
- `podcastData` 与 `podcastTab` 直接持有 `netease.Podcast`/`Program`，
  见 `internal/app/ui_podcast.go:32-40`、`internal/app/ui_podcast.go:296-298`。
- `commentState.thread string` 直接保存网易云线程名，见
  `internal/app/ui_comments.go:21-31`。
- 播放恢复会话直接序列化 `netease.Track`，见
  `internal/player/player.go:1333-1348`，`app` 只透传
  `player.Session`，见 `internal/app/session.go:87-111`。

页面不是组件树，而是按路由分发的 Go 页面函数（`internal/app/ui_main.go:380-426`）。
因此“组件直接 import API”在本项目里的准确说法是“页面/状态文件直接
依赖 `internal/netease` 类型和函数”。

### 1.8 规模统计

统计口径：`internal/**/*.go`，排除 `_test.go`；`netease.*` 包含类型、
常量、函数和错误。

| 层 | 直接 import `internal/netease` 的文件 | `netease.*` 引用 |
| --- | ---: | ---: |
| `internal/app` | 39 | 305 |
| `internal/player` | 11 | 99 |
| `internal/lyricsource` | 1 | 1 |
| **合计** | **51** | **405** |

补充数字：

- `internal/netease` 生产文件 12 个，约 3,046 行（非空 2,838 行）。
- 测试中直接 import 网易云包的文件 59 个（app 43、player 16）。
- app 中真正调用网络 API（而不只是使用类型/`Sized`）的文件 13 个：
  `ui_main.go`、`ui_search.go`、`ui_artist.go`、`ui_album.go`、
  `ui_account.go`、`ui_playlistedit.go`、`ui_radio.go`、`ui_comments.go`、
  `ui_podcast.go`、`ui_user.go`、`ui_like.go`、`pickup.go`、`artwork.go`。
- player 中真正调用网络 API 的是 `player.go`（`SongURLOnceContext`、
  `Fetch`、`Lyrics`）和 `sources.go`（补源调度）；其余文件主要是类型穿透。

按引用次数排序的主要文件：

| 文件 | 引用数 | 角色 |
| --- | ---: | --- |
| `internal/player/player.go` | 37 | 队列、当前曲目、取流、歌词、会话 |
| `internal/app/ui_account.go` | 25 | 登录态、二维码、账号页 |
| `internal/app/ui_playlistedit.go` | 24 | 歌单 CRUD、收藏 |
| `internal/app/ui_radio.go` | 23 | FM、心动模式、电台队列 |
| `internal/app/ui_search.go` | 22 | 搜索与建议 |
| `internal/app/ui_podcast.go` | 19 | 播客详情、节目、订阅 |
| `internal/app/ui_phone_search.go` | 16 | 手机搜索分栏 |
| `internal/player/cache.go` | 14 | 以网易云 ID/音质为缓存键 |
| `internal/app/ui_artist.go` | 13 | 歌手页、作品、动态、关注 |
| `internal/app/ui_comments.go` | 12 | 评论线程与点赞 |

### 1.9 已有但局部的 provider 抽象

#### 播放补源 `internal/unlock`

- 内部 `source` 接口只有 `name/search/stream` 三个方法，见
  `internal/unlock/unlock.go:96-100`。
- `FindContext` 按顺序搜索候选，每个 provider 8 秒预算，YouTube 60 秒，
  见 `internal/unlock/unlock.go:105-184`。
- 它只接受 `Query{Name, Artists, Duration}`，返回 `unlock.Stream`；
  没有目录、登录、歌单、搜索类型，也没有稳定 `TrackRef`。
- 当前播放器把它当作“网易云拿不到完整歌曲时的补源”，不是完整音源。

#### 目录源 vs 仅取流源

- **目录源**实现 `MusicSource`，由注册中心登记，可以出现在
  `Registry.List()`、当前音源选择和 `Track.Ref.Source` 里。网易云属于这
  一类；本地与 Subsonic 接入后也属于这一类。
- **仅取流源**只回答“这首歌从哪里能拿到音频”，没有目录、搜索、登录、
  歌单或稳定条目身份。酷我、YouTube 和 `internal/unlock` 的轮转属于这
  一类，`source.SourceKuwo` / `source.SourceYouTube` 只用于标记
  `StreamInfo.Source`。
- 仅取流源**不注册**进 `source.Registry`，不出现在 `Registry.List()`，
  不进入任何源切换界面，也不写入 `Track.Ref.Source`。现有位置是
  `internal/player/sources.go` 的 `resolveWithSource` 轮转，底层由
  `internal/unlock` 提供 `kuwo` 与 `youtube`；它是文档化的扩展点，不是
  完整音源。

#### 歌词补源 `internal/lyricsource`

- `Provider` 接口是 `Name/Lookup(Metadata)`，见
  `internal/lyricsource/resolver.go:31-35`。
- `Resolver` 按用户设置的顺序尝试，缓存结果，返回 `Result{Source, SourceID, Lines, Verbatim}`，
  见 `internal/lyricsource/resolver.go:37-133`。
- 网易云 provider 只取 `netease.LyricsContext`，见
  `internal/lyricsource/resolver.go:154-187`。
- 歌词来源与音频来源可以不同（网易云歌曲用 QQ 歌词），因此歌词应保持
  独立于音频 `MusicSource` 的聚合器；`MusicSource.GetLyric` 只返回本音源
  原生歌词。

### 1.10 现状里的关键缺口

1. **没有统一身份**：所有 ID 是 `int64`，网易云歌曲、专辑、歌单、播客
   各自命名空间不同；跨源后必须用 `(source, id)`。
2. **目录请求不可取消**：`get/post` 没有 context，切换页面/关闭窗口时
   旧请求无法停止。
3. **模型泄漏**：`ar/al/dt/fee/privilege/specialType/subed` 等字段直接进入
   app、player、session JSON 和缓存元数据。
4. **缓存键不带 source**：不同音源的同名 ID 会碰撞；YouTube 用特殊
   `youtube` level 绕过。
5. **音质不是枚举**：设置、缓存、请求、补源都用字符串 level，降级规则
   分散在网易云服务端、缓存查询和补源 provider 里。
6. **能力不可声明**：页面只能假定“网易云全都有”，无法在缺歌单、缺推荐、
   缺登录的本地源上复用。
7. **错误语义分散**：`netease.ErrUnavailable`、`unlock.ErrNotFound`、
   `SongURLStatusError`、`HTTPStatusError` 混在播放器里判断。

## 2. 接口设计

### 2.1 设计原则

- **目录与播放分开**：目录负责找歌、专辑、歌手、歌单；取流负责把一个
  `Ref` 变成可播放的 URL/文件。两者可以有不同实现，但都由同一个音源
  标识。
- **`Ref` 是不可解析的身份**：`Ref{Source, ID}`，ID 是字符串。上层不
  知道也不关心它是网易云 `int64`、本地路径哈希还是 Subsonic 字符串。
- **能力先声明，再调用**：页面先读 `Capabilities`，不支持的入口直接隐藏，
  而不是等错误。
- **可选服务分组**：登录、我的音乐、播客、评论、电台、MV、目录浏览、
  播放上报各自是子接口；音源不支持时返回 nil。
- **接口不暴露原始响应**：适配器内部可以保留网易云原始结构，但不得把
  原始 JSON 或网易云字段塞进统一模型。
- **取消与超时是一等公民**：所有方法第一个参数是 `context.Context`。
  聚合层为每个音源分配独立预算，父 context 取消时全部停止。

### 2.2 核心接口

完整定义见 `internal/source/source.go`。核心形状如下：

```go
type MusicSource interface {
    ID() SourceID
    DisplayName() string
    Capabilities() Capabilities

    Search(ctx, SearchRequest) (SearchResult, error)
    SearchSuggest(ctx, string) (SearchSuggestions, error)
    GetTrack(ctx, Ref) (*Track, error)
    GetTracks(ctx, []Ref) ([]Track, error)
    GetStreamURL(ctx, StreamRequest) (*StreamInfo, error)
    GetLyric(ctx, Ref) (*Lyric, error)

    GetAlbum(ctx, Ref, PageRequest) (*AlbumDetail, error)
    GetArtist(ctx, Ref) (*ArtistDetail, error)
    GetArtistTracks(ctx, ArtistTracksRequest) (TrackPage, error)
    GetArtistAlbums(ctx, ArtistAlbumsRequest) (AlbumPage, error)
    GetArtistEvents(ctx, ArtistEventsRequest) (EventPage, error)
    GetPlaylist(ctx, Ref, PageRequest) (*PlaylistDetail, error)
    GetCharts(ctx) ([]Chart, error)
    GetRecommend(ctx, RecommendRequest) (*Recommendation, error)

    Auth() AuthService
    Library() LibraryService
    Podcasts() PodcastService
    Comments() CommentService
    Radio() RadioService
    Videos() MVService
    Reporter() PlaybackReporter
}
```

为什么不是把 40 个网易云函数逐个搬进一个接口：

- 本地源只需要 `Search/GetTrack/GetStreamURL` 和可选的 `BrowseService`，
  不需要登录、评论、私人 FM；强制实现会制造大量空方法。目录浏览是独立
  可选接口，调用方把源断言成 `BrowseService`。
- 播客、评论、歌词、我的音乐是不同生命周期的能力，拆成子接口后，
  页面可以只依赖自己需要的那部分。
- 但目录主路径保持在一个接口里，避免页面为了取一首歌而拼多个接口。

播放器只依赖最小接口 `StreamResolver`（`internal/source/source.go`），
它只有一个 `GetStreamURL` 方法。这样播放器不必知道完整目录能力，也
不依赖 `internal/netease`。

### 2.3 统一模型

完整定义见 `internal/source/model.go`。核心模型：

```go
type Track struct {
    Ref                  Ref
    Kind                 TrackKind
    Title                string
    Aliases              []string
    Artists              []Artist
    Album                *Album
    Duration             time.Duration
    CoverURL             string
    WebURL               string
    Availability         Availability
    PodcastRef, EpisodeRef *Ref
}

type Album struct {
    Ref        Ref
    Title      string
    Artists    []Artist
    CoverURL   string
    ReleasedAt time.Time
    TrackCount int
}

type Artist struct {
    Ref       Ref
    Name      string
    Aliases   []string
    AvatarURL string
    HeaderURL string
    Followed  bool
}

type Playlist struct {
    Ref          Ref
    Title        string
    CoverURL     string
    Owner        User
    TrackCount   int
    IsLiked      bool
    IsPrivate    bool
    IsSubscribed bool
}

type Lyric struct {
    Source         SourceID
    Track          Ref
    Lines          []LyricLine
    HasTranslation bool
    HasWordTiming  bool
}

type StreamInfo struct {
    Track        Ref
    Source       SourceID // 实际取流音源，补源时可能不同于 Track.Source
    Delivery     StreamDelivery
    URL          string
    LocalPath    string
    Headers      map[string]string
    Format       AudioFormat
    Quality      Quality
    Bitrate      int
    Size         int64
    ExpiresAt    time.Time
    RequiresAuth bool
    Transcoded   bool
}
```

`Availability` 是统一的可播放语义：

```go
type Availability struct {
    Playable             bool
    RequiresLogin        bool
    RequiresSubscription bool
    RegionLocked         bool
    Reason               string
    MaxQuality           Quality
}
```

它代替当前 UI 直接调用 `Track.Playable()`/`Track.Unlockable()`，也避免
把网易云 `fee`/`privilege` 泄漏出去。

### 2.4 网易云原始模型到统一模型的映射

适配器放在未来的 `internal/source/netease`（或 `internal/netease/sourceadapter`），
只依赖 `internal/netease` 和 `internal/source`，不反向让 `internal/netease`
依赖 `internal/source`。

| 网易云 | 统一模型 | 规则 |
| --- | --- | --- |
| `Track.ID int64` | `Track.Ref{Source:"netease", ID:strconv.FormatInt}` | 字符串化；上层不得再转回 int64 |
| `Track.Name` | `Track.Title` | 直接 |
| `Track.Artists` (`ar`) | `Track.Artists` | 每个 artist `ID` 转 `Ref`；没有 ID 的只保留名字 |
| `Track.Album` (`al`) | `Track.Album` | `PicURL` → `CoverURL`；`ID` → `Ref` |
| `Track.Duration` (`dt`, ms) | `Track.Duration` | `time.Duration(ms) * time.Millisecond` |
| `Track.Alias` (`alia`) | `Track.Aliases` | 直接 |
| `Track.Fee` + `Track.Privilege` | `Track.Availability` | `fee==1/4`、`st<0`、`pl==0` 转成 `RequiresSubscription/Playable/Reason/MaxQuality` |
| `Track.ProgramID/PodcastID` | `Kind=podcast_episode` + `PodcastRef/EpisodeRef` | 播客节目也建模为 `Track`，但不泄漏 `programId` 字段名 |
| `Track.Reason` | `Track.RecommendationReason` | 每日推荐理由 |
| `Track.Thread()` | 不进入统一模型；由网易云 `CommentService` 内部用 Ref 生成 | 线程名是网易云实现细节 |
| `Track.URL()` | `Track.WebURL` | 适配器生成网页地址 |
| `Playlist.coverImgUrl/picUrl` | `Playlist.CoverURL` | 优先 `coverImgUrl`，否则 `picUrl` |
| `Playlist.specialType==5` | `Playlist.IsLiked` | 喜欢歌单 |
| `Playlist.privacy==10` | `Playlist.IsPrivate` | 直接 |
| `Playlist.subscribed` | `Playlist.IsSubscribed` | 直接 |
| `Playlist.tracks + trackIds` | `PlaylistDetail.Tracks + TrackRefs` | 只加载当前页；缺失的 ID 保留为 Ref |
| `ArtistProfile.img1v1Url` | `Artist.AvatarURL` | 方图 |
| `ArtistProfile.picUrl` | `Artist.HeaderURL` | 宽图 |
| `ArtistProfile.followed` | `Artist.Followed` | 直接 |
| `Stream.Level` (`standard/higher/exhigh/lossless/hires`) | `StreamInfo.Quality` | 见 2.6 映射表 |
| `Stream.Type` (`mp3/flac`) | `StreamInfo.Format` | 转 `AudioFormat` |
| `Stream.Size` | `StreamInfo.Size` | 直接 |
| `Stream.Path`（补源下载到本地） | `StreamInfo.LocalPath` + `DeliveryLocalFile` | 不允许上层把它当 URL |
| `Stream.Gain/Peak` | **不进入 StreamInfo** | 响度归一化属于播放器/`internal/loudness`，不是音源身份 |
| `Comment.IPLocation` | `Comment.Location` | 直接 |
| `Podcast/Program` | `Podcast` / `Track(Kind=podcast_episode)` | 节目音频作为 Track 的流 |
| `Profile` | `User` | `userId` → `Ref`；`avatarUrl` → `AvatarURL` |

映射层应写表驱动测试，但只测试真正会坏的行为：ID 转换、毫秒/时长、
权限到 `Availability` 的语义、`StreamInfo.Quality` 与实际 level 不一致、
播客节目与普通歌曲的区分。不要测试字段展示顺序或界面标签。

### 2.5 多音源聚合策略

目录仍按激活源：首页、推荐、榜单、我的音乐、登录态都在当前音源内工作。
搜索是例外：一次搜索并发问所有已启用且声明了对应 `CapSearch*` 能力的
音源，结果按源分组返回，由 UI 分源展示。切换激活源只改变目录和默认搜索
范围，不改变已经点开的曲目的播放源。

#### 为什么按源分组，不做跨源去重

- 同一首歌在不同源里是不同实体：现场版、重制版、翻唱、同名不同歌、
  时长只差几秒；按标题/歌手/时长去重会误合并。
- 分页无法对齐：网易云 offset、Subsonic offset/size、本地游标的结果数
  和顺序都不同；“第 2 页”没有统一定义。
- 身份、收藏、歌单、播放历史都以 `Ref{Source, ID}` 记账；跨源合并会
  让“同一首歌”的身份变得不可判定。
- 失败隔离和超时会让结果先后到达，合并列表会跳；分组列表可以稳定地
  先显示已经返回的源。
- 因此聚合层只做“并发查询 + 分组 + 截断”，不做去重，也不偷偷用另一个
  源替换结果。

#### 聚合入口与失败隔离

- `source.SearchSources(ctx, registry, AggregateSearchRequest)` 是独立函数，
  不是 `MusicSource` 的方法：跨源搜索不是任何一个源的能力。
- 按 `Registry.EnabledSources()` 的顺序并发启动；结果组保持这个顺序，
  不按完成先后重排。
- 每个源只取前 `Limit` 条，默认
  `DefaultAggregateSearchLimit = 20`。这个值通过
  `SearchRequest.Page.Limit` 传给源，返回后再截断一次，防止源忽略分页。
- 每个源有独立的 `PerSourceTimeout`，默认 10 秒，并且仍受调用方传入的
  总 `ctx` 约束。一个源超时、报错或 panic 只写进它自己的
  `AggregateSearchGroup.Err`，其他源的结果照常返回。
- 没有声明对应 `CapSearch*` 的源直接跳过，不算错误；禁用的源不参与。
- 父 `ctx` 取消时所有源一起停止，未完成的组带 `CodeCanceled`。
- 延迟受最慢的源影响：调用方应设置总超时，UI 可以边到边显示，而不是
  等所有源都完成才渲染。

#### 取流按曲目所属源

聚合结果里的每条 `Track` 都带自己的 `Ref`。播放器取流时按
`Ref.Source` 查注册中心（`Registry.Lookup`），**不读当前激活源**：

- 当前激活源是本地时，点网易云的搜索结果仍然向网易云取流。
- 当前激活源是网易云时，点本地搜索结果仍然按本地源/本地文件播放。
- 跨源补源（酷我/YouTube）只改变 `StreamInfo.Source`，不改变
  `Track.Ref`；补源和聚合搜索是两件事。
- 只有目录源可切换；仅取流源只作为取流 fallback，不进入音源列表。

兼容期注意：播放器仍以 `netease.Track` 作为队列模型，本地文件用负数
id 表示，其余 id 视为网易云。因此“按 ref 取流”目前覆盖网易云与本地；
接入第三个使用字符串 id 的目录源前，需要给播放器队列补一个真正的
`source.Ref` 载体（或在兼容模型上增加源字段），否则无法区分同为正数
id 的不同源。

### 2.6 音质协商

#### 统一枚举与网易云映射

| 统一 `Quality` | 网易云 level | 说明 |
| --- | --- | --- |
| `QualityLow` | `standard` | 约 128 kbps |
| `QualityMedium` | `higher` | 约 192 kbps |
| `QualityHigh` | `exhigh` | 约 320 kbps |
| `QualityLossless` | `lossless` | FLAC/CD 级 |
| `QualityHiRes` | `hires` | 高于 CD |

酷我/YouTube 的现有映射：

- 酷我无损 → `QualityLossless`；有损按 320/192/128 映射到
  `QualityHigh`/`QualityMedium`/`QualityLow`（`internal/unlock/kuwo.go:138-153`）。
- YouTube 当前固定 `higher` 与 M4A/AAC（`internal/unlock/youtube_go.go:147`），
  适配器应把它标成 `QualityMedium` 或按实际码率标 `QualityUnknown`，
  不要伪装成无损。
- 本地文件按文件头/标签得到格式和码率；无法判断时 `QualityUnknown`，
  但 `Format` 仍必须准确。
- Subsonic 原文件与转码流分别标记：转码时 `Transcoded=true`，`Quality`
  取实际转码参数，不取“原文件可能有”的档位。

#### 降级链

请求 Q 时，适配器/聚合层按以下顺序尝试：

```text
Q -> Q-1 -> ... -> QualityLow
```

只尝试 `Capabilities.Qualities` 中声明支持的档位。`AllowQualityFallback=false`
时不允许降级，直接返回 `CodeUnavailable`。最终以 `StreamInfo.Quality` 为准：

- 缓存查询应从实际档位开始向上找，而不是假设请求档位一定被满足。
- UI 的音质徽标显示实际值；请求值只用于设置页。
- 任何源都不得把有损音频重新封装后标成 `QualityLossless`。
- 取流结果带 `ExpiresAt`；缓存命中前检查是否过期，过期就重新协商。

#### 与缓存的关系

当前缓存键是 `<netease id>-<level>`，见 `internal/player/cache.go:50-82`。
新缓存键必须至少包含：

```text
sourceID / trackID / quality / format
```

否则不同音源的相同字符串 ID 会碰撞。迁移期可以：

1. 新写入使用 `v2` 元数据，包含 `source.Ref`、实际 `Quality`、`Format`、
   `StreamInfo.ExpiresAt`。
2. 读取时先找 v2；找不到再按旧规则读 v1（仅对 `SourceNetEase` 生效）。
3. 旧文件保留到自然淘汰，不做一次性大规模重命名。

### 2.7 生命周期、注册中心与错误隔离

#### 注册与懒加载

- 编译期注册工厂，配置只决定启用/禁用与参数；不引入 Go `plugin` 动态加载。
  跨平台签名、Windows、Android 和静态链接都不适合动态 `.so`。
- `SourceFactory.Open` 只在第一次真正访问时调用；注册中心缓存一个实例。
- 注册中心只收目录源。仅取流补源（酷我/YouTube）不注册，播放器的
  `StreamResolver` 链是它们唯一的入口。
- 音源实例必须并发安全：播放器预载、混音、页面加载可能同时调用它。
- 登录态由 `AuthService` 自己持有；注册中心不解析音源 cookie/token。
- 音源配置变更时，关闭旧实例、清空登录态缓存，再按需重建。

#### 错误模型

统一错误用 `SourceError{Source, Op, Code, Retryable, UnavailableKind, Err}`：

| Code | UI/播放器行为 |
| --- | --- |
| `CodeUnsupported` | 隐藏入口或回退到“不支持” |
| `CodeUnauthorized` | 引导登录/重新登录 |
| `CodeForbidden` | 提示权限不足，不自动重试 |
| `CodeNotFound` | 搜索无结果，或播放自动跳过 |
| `CodeUnavailable` | 当前源无版权/无音源，可进入补源 |
| `CodeRateLimited` | 退避后重试，不立刻打爆 |
| `CodeTemporary` | 可重试；不要误判为下架 |
| `CodeCanceled` | 静默丢弃，不弹错误 |
| `CodeConfig` | 设置页提示配置错误 |
| `CodeDecode` | 解码失败，不能当作“歌曲不存在” |

`CodeUnavailable` 保留为粗类；需要细分时读 `UnavailableKind`：
`no_copyright`、`region_restricted`、`needs_payment`、`taken_down`、`other`。
网易云的原因通过 `errors.Is(err, netease.ErrNoCopyright)` 等判断，
这些 sentinel 都 `%w` 包装 `ErrUnavailable`，旧调用方不受影响。

播放器只调用一个判据 `source.ClassifyStreamError(err) StreamVerdict`：

- `Retry`：网络、超时、限流、解码或未知临时失败。只重试当前源，
  **绝不跳歌、绝不自动换源**。
- `ChangeSource`：当前源永久放不了这首歌，且别的源可能有时才置位。
- `Skip`：只在 `ErrNoPlayableSource` 时置位，表示所有已启用源都明确
  回答“放不了”。没有这个标记，队列不会自动跳歌。

#### 隔离与取消

- 聚合/补源每一轮给每个源独立超时；一个源超时或 panic 不能拖垮整体。
- 部分结果优先：搜索只要求至少一个源成功；失败源在结果里带状态。
- 连续网络失败应触发源级退避，类似当前 `youtubeDown`
  （`internal/player/player.go:64-66`、`internal/player/sources.go:57-62`），
  但提升为注册中心的健康状态，而不是播放器里的特例。
- 所有调用传 `ctx`；播放器切歌时调用 `loadCancel`
  （`internal/player/queue.go:255-256`），歌词切换时调用 `lyricCancel`
  （`internal/player/player.go:934-936`），新目录请求也应遵循同一规则。

### 2.8 本地文件系统源与 Subsonic 类 HTTP 源

两者都实现同一个 `MusicSource`，差异在于目录浏览、分页和取流交付方式。

| 维度 | 本地文件系统源 | Subsonic 类 HTTP 源 |
| --- | --- | --- |
| ID | 规范化路径的稳定哈希；同一文件重命名后可以保持不变（若要支持移动，需要额外 inode/标签索引） | 服务端返回的字符串 ID |
| 目录 | `BrowseService.BrowseRoots` 列文件夹，`Browse` 列文件 | `BrowseRoots` 列音乐库/文件夹/歌手/专辑，`Browse` 通过 HTTP 分页 |
| 分页 | 扫描后可同步返回；大库应异步索引并用 Cursor/Offset 分页 | HTTP 请求天然异步；使用 offset/size 或服务端游标 |
| 搜索 | 本地内存索引（标题/歌手/专辑），可用游标分页 | `search3` 等接口，按 offset 分页 |
| 取流 | `StreamInfo.Delivery=local_file`，`LocalPath` 指向音频文件；无鉴权、无过期 | `Delivery=url` 或 `proxy`，URL 可能带 token，`Headers` 可放鉴权头，`ExpiresAt` 按服务端能力设置 |
| 音质 | 读文件格式/码率；无损文件 `QualityLossless`，未知则 `QualityUnknown` | 原文件与转码流分开；`Transcoded=true` 表示服务端转码 |
| 登录 | 无 | `AuthService` 可用密码或令牌；也可由系统凭据存储托管 |
| 推荐/评论/播客 | 不支持，能力位为 0 | 取决于服务端；通常只有目录和播放 |
| 扫描同步 | 首次扫描可能很久：先返回空页 + `HasMore=true`，后台索引完成后刷新 | 不需要本地索引 |
| 失败语义 | 文件被移动/删除 → `CodeNotFound`；权限问题 → `CodeForbidden` | HTTP 401/403/404/5xx 映射到对应 Code |

如果一个源无法直接暴露音频 URL（例如需要解密、特殊 header、协议转换），
它有两种合法做法：

1. 先下载/缓存到本地，返回 `DeliveryLocalFile` 与 `LocalPath`；
2. 起一个仅监听回环地址的代理，返回 `DeliveryProxy` 与代理 URL。

播放器只认 `StreamInfo` 的三种交付方式，不写任何源特判。代理 URL 也必须
带 `ExpiresAt` 或生命周期结束回调，避免永久占用端口/内存。

### 2.9 登录、我的音乐与播放上报

- 登录统一为 `AuthService`：`Status`、`Begin`、`Poll`、`Login`、`Logout`。
  当前网易云只有二维码登录，因此 `Capabilities.AuthMethods` 只应包含
  `AuthQRCode`；未来手机号/密码登录只需增加方法，不改页面状态机。
- `CapLogin*` 能力位控制设置/账号页显示哪种入口。
- “我的音乐”统一为 `LibraryService`：喜欢、歌单 CRUD、关注歌手、订阅播客。
  本地源可以返回 nil。
- 播放上报是可选 `PlaybackReporter`。网易云适配器已声明
  `CapPlaybackReport` 并实现写入，但播放器目前没有上报触发点，因此尚未
  接入；接入后只能在播放流程明确“一次播放”时调用存在的 reporter，
  不能假设每个源都有。
- 评论、播客、私人 FM 都是可选服务；不支持时页面按能力位隐藏，而不是
  显示一个永远报错的入口。

### 2.10 推荐粒度

推荐不要做成“一个巨大的网易云 API 镜像”。建议粒度：

1. **必须抽象**：`Ref`、`Track/Album/Artist/Playlist`、`Search`、`GetTrack`、
   `GetStreamURL`、`GetLyric`、`GetAlbum/GetArtist/GetPlaylist`、`GetCharts/GetRecommend`。
2. **可选抽象**：登录、我的音乐、播客、评论、私人 FM、MV、播放上报。
3. **保持独立**：歌词补源、播放补源、响度归一化、音频解码、缓存都不是
   `MusicSource` 的职责。
4. **不要抽象**：网易云的 `api/song/lyric/v1`、`weapi` 参数、cookie 名、
   `ar/al/dt/fee`、评论线程名、`Sized` 的 CDN 参数。它们只属于适配器。

### 2.11 音源启用与顺序（F1）

设置页把音乐源保存为 `settings.json` 的 `sources` 数组，数组顺序就是
用户顺序：

```json
{
  "activeSource": "netease",
  "sources": [
    { "id": "netease", "enabled": true },
    { "id": "local", "enabled": false }
  ]
}
```

选择有序数组而不是 `sourceOrder` 加 `sourceEnabled` 映射，是因为启用状态
与位置总是一起读写：一个字段不会出现两处记录漂移，也沿用了
`lyricsSources` 的既有形状。缺失的源视为新注册的源，默认启用并排在末尾；
旧文件只有 `activeSource` 时，所有已注册源默认启用，原激活源保持不变。

注册中心对外的视图：

- `Registry.OrderedSources() []SourceInfo`：全部已注册源，按用户顺序，
  含停用项，供设置页使用。
- `Registry.EnabledSources() []SourceInfo`：只含启用的源，按用户顺序。
- `Registry.SetSourceEnabled(ctx, id, enabled)` / `Registry.MoveSource(ctx, from, to)`：
  改启用状态和顺序，先落盘再改内存；最后一个启用源不能停用。
- `Registry.ActiveID()` / `Registry.Active(ctx)` / `Registry.SetActive(ctx, id)`
  仍是激活源的唯一读写点；停用当前激活源时，激活源切到顺序里第一个仍
  启用的源。

下一轮的侧边栏胶囊应调用：

```go
infos := source.DefaultRegistry().EnabledSources()
```

`infos` 已经按用户顺序过滤掉停用源，每项带 `ID` 和 `DisplayName`，侧边栏
不需要再读 `settings.Sources`，也不需要自己排序。切换胶囊时调用
`source.DefaultRegistry().SetActive(ctx, infos[i].ID)`。

## 3. 迁移路径

原则：每一步都能单独合并，且每一步都能保持现有网易云功能可用。不要
一次性把所有 `netease.*` 替换成 `source.*`。

### 第 0 步：契约与文档（本阶段）

- 新增 `internal/source/source.go` 与 `internal/source/model.go`。
- 不改任何调用方，不接实现。
- 验收：`gofmt` 通过；类型只依赖标准库；没有 `internal/netease` import。

### 第 1 步：网易云目录适配器（只读）

- 新增 `internal/source/neteaseadapter`（名称可调整），实现
  `MusicSource` 的目录方法和 `GetLyric`，内部调用现有 `internal/netease`。
- 先实现：`ID/DisplayName/Capabilities`、`Search`、`GetTrack(s)`、
  `GetAlbum`、`GetArtist`、`GetArtistTracks/Albums`、`GetPlaylist`、
  `GetCharts`、`GetRecommend`、`GetLyric`。
- 权限映射集中在一个 `mapAvailability(netease.Track) Availability`；
  音频音质映射集中在 `mapQuality(level)`。
- 加映射测试：ID、`dt` 毫秒、`ar/al`、`fee/privilege`、播客节目、
  实际 level 低于请求 level。
- 不接 app，先让适配器自己可测；这一步可以并行于第 2 步。

### 第 2 步：播放器取流边界

- 播放器改为依赖 `source.StreamResolver`，不再直接依赖
  `netease.SongURLOnceContext` 的返回类型。
- 把 `source.Track` 临时从 `netease.Track` 适配出来：播放器仍可保存
  `netease.Track` 作为兼容状态，但取流入参/结果用 `source.Ref`/`StreamInfo`。
- 缓存 key 升级为 `sourceID/trackID/quality`；读取兼容旧 v1。
- 补源链实现 `StreamResolver`：当前网易云 → 酷我 → YouTube，保留现有
  轮次、预算和错误分类，但错误统一为 `SourceError`。
- 验收：切歌取消、音质实际值、缓存命中、补源失败/下架/网络错误语义
  与现状一致。

### 第 3 步：app 目录访问门面

- 在 app 内引入一个薄门面（例如 `internal/app/catalog.go`），页面只调用
  `catalog.Search/Playlist/Album/...`，不再直接写 `netease.SearchPage`。
- 按页面分批替换，每批独立合并：
  - 3a：首页、每日推荐、榜单、歌单详情（`ui_main.go`、`ui_daily.go`、`ui_pages.go`）。
  - 3b：搜索、搜索建议、手机搜索（`ui_search.go`、`ui_suggest.go`、`ui_phone_search.go`）。
  - 3c：歌手、专辑、用户、动态（`ui_artist.go`、`ui_album.go`、`ui_user.go`、`ui_events.go`）。
  - 3d：播客、评论、私人 FM/心动模式（`ui_podcast.go`、`ui_comments.go`、`ui_radio.go`）。
- 路由先保留 `route.id int64` 兼容网易云；增加 `route.source source.SourceID`
  （默认 `netease`），为后续非 int64 ID 留出空间。
- 每批替换后用现有 UI 测试验证交互；不要写“某个标签显示”的脆弱测试。

### 第 4 步：登录、喜欢、歌单编辑与我的音乐

- 用 `AuthService` 替换 `ui_account.go` 里的 `QRKey/QRCheck/Account`。
- 用 `LibraryService` 替换 `ui_like.go`、`ui_playlistedit.go`、`ui_user.go`
  里的喜欢/歌单/关注/订阅。
- 旧的 `settings.LyricsSources` 保留为歌词源设置；音源设置新增
  `activeSource` 和每源参数，但不要复用歌词源 ID 的含义。
- 验收：扫码登录、恢复会话、喜欢、建歌单、加歌、收藏、关注、订阅的
  行为不变。

### 第 5 步：本地文件系统源

- 先做只读：浏览目录、搜索本地索引、播放本地文件。
- 暂不要求首页推荐、评论、私人 FM；能力位为 0 的入口在 UI 隐藏。
- 先同步扫描小型目录，再升级为后台索引 + Cursor 分页；大目录首次进入
  不能卡住 UI。
- 这是验证 `BrowseService`、`DeliveryLocalFile`、`QualityUnknown` 的最小源。

### 第 6 步：Subsonic 类 HTTP 源

- 实现 `AuthService`、`BrowseService`、`Search`、`GetStreamURL`。
- 处理 URL token/header/过期、服务端转码、offset 分页。
- 用假 HTTP 服务器测试错误映射、取消、分页和过期重取；不要依赖真实
  服务端做日常测试。

### 第 7 步：多音源 UI 与聚合搜索

- 增加当前音源切换；按能力位决定首页、搜索页签、我的音乐入口。
- 搜索页对每个已启用且声明 `CapSearch*` 的源分组展示结果；聚合入口使用
  `source.SearchSources`，不把结果合并去重。
- 聚合结果按来源分组，不做自动跨源替换；点击某条结果时用它自己的
  `Ref` 播放。
- 最后加架构守卫测试：`internal/app` 和 `internal/player` 不得导入
  `internal/netease`，`internal/netease` 不得导入 `internal/source`。

## 4. 建议的并行拆工

第 0 步完成后，可以并行开四条线：

1. **网易云适配器**：目录模型映射、能力位、错误映射、测试。
2. **播放器取流边界**：`StreamResolver`、缓存 v2、旧缓存兼容、补源链统一。
3. **app 目录门面**：先定义门面接口与 `route.source`，然后按 3a/3b/3c/3d
   分批替换页面；每条小批都可独立合并。
4. **新音源原型**：本地文件源和 Subsonic 源分别实现，互相独立；它们也
   是检验接口是否过度设计的最好方式。

依赖关系：

```text
第 0 步（契约）
  ├─ 第 1 步（网易云适配器） ── 第 3 步（app 门面）
  ├─ 第 2 步（播放器边界） ──── 第 3 步
  ├─ 第 5 步（本地源） ──────── 第 7 步（多源 UI）
  └─ 第 6 步（Subsonic） ────── 第 7 步
```

第 4 步（登录/我的音乐）可以在第 1 步之后并行；第 7 步必须等至少一个
非网易云源可浏览、可播放之后再做。

## 5. 验收与风险

### 必须保持的现有行为

- 网易云扫码登录、会话恢复、失效后清理。
- 标准/较高/极高/无损/Hi-Res 请求；实际低于请求时 UI 显示实际档位。
- VIP/付费/下架歌曲不误判：网络失败不自动跳过；手动选歌不偷偷换歌。
- 网易云 → 酷我 → YouTube 的补源顺序、超时、取消和连续失败退避。
- 播放缓存命中、LRU 清理、退出恢复队列与进度。
- 歌词网易云/QQ 的独立优先级与缓存。

### 主要风险

- **ID 迁移**：`route.id int64` 和 session JSON 兼容是最容易出问题的地方；
  必须保留旧会话读取，再逐步写入新格式。
- **缓存碰撞**：带 source 的新 key 与旧缓存共存；先读 v2 再回退 v1。
- **模型过度复制**：`source.Track` 与 `netease.Track` 并存期间会重复；
  应集中在适配器转换，不允许页面同时操作两套模型。
- **补源误当聚合**：补源只改变 `StreamInfo.Source`，不改变 `Track.Ref`；
  否则播放历史和喜欢会串源。
- **能力位与实现不一致**：能力位必须由适配器测试覆盖，不能只写在文档里。
- **取消不彻底**：目录请求目前大多是 `context.Background()`；替换时
  要给每个页面请求建立 context，并在页面离开/重搜时取消。

### 本阶段验证

- 新增文件只依赖 Go 标准库。
- `gofmt` 通过。
- 未运行构建、测试或安装依赖：本阶段只新增类型和文档，且按任务约束不
  触发构建。
