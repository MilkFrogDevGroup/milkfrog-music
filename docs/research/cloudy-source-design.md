# Cloudy 的音源设计调研

> 调研对象：<https://github.com/nya-owo/cloudy>
> 读取版本：`main` @ `d4d449ff7834690dc4a0dac86a98d49b272410b4`（2026-12-08 01:20 +0800，`mygo.json` 版本 1.4.6）
> 方法：完整 clone 仓库后阅读源码（`--depth 1`），下文所有代码片段、路径、行号均来自该 commit 的真实文件。

---

## 0. 结论先行：cloudy 里**没有**音源抽象

这是本次调研最重要的发现，也是必须先说清楚的前提，否则后面每一条都会被误读。

- 全仓库**不存在** `MusicSource` / `Provider` / `Source` 之类的音源接口。唯一的 `type Source interface` 在 `internal/speech/speech.go:27`，那是给语音识别喂 PCM 采样的音频流接口，与音乐音源无关。
- **没有 registry**，没有插件目录、没有动态加载、没有编译期注册宏、没有按配置切换音源。
- 支持的平台**只有网易云一个**（外加"本地文件"这一条旁路）。代码里出现"酷狗"，只出现在**歌词**抓取（`internal/wordlyrics`），不是音源。
- 唯一的"统一数据模型"是 `netease.Track` —— 一个**直接映射网易云 JSON 字段**的结构体，被当作全应用的通用歌曲类型用（`internal/app` 里 `netease.Track` 出现 863 次）。

所以这份文档的定位需要调整：**cloudy 不是"多音源抽象"的样本，而是"单音源做到极致 + 事后硬塞进第二类数据"的样本**。它对我们的价值不在于"抄它的接口"，而在于：

1. 它把"单源"的边界推到了什么程度、代价是什么（量化数据在 §7）；
2. 它在没有抽象的前提下，用哪些**缝隙**（seam）实现了可测试、可替换、可局部降级；
3. 它踩过的坑，正好是我们做 `MusicSource` 时要提前避开的。

---

## 1. 它是什么：技术栈与仓库结构

| 项 | 事实 | 出处 |
|---|---|---|
| 语言 | Go（751 个 `.go` 文件，go 1.27.3） | `go.mod` |
| UI 框架 | [MyGo](https://github.com/egoist/mygo)（作者 fork 版），**立即模式 GPU 自绘，不用 WebView** | `go.mod` 的 `replace github.com/egoist/mygo => github.com/nya-owo/mygo`；README |
| 平台 | Windows（主力）/ macOS 13+ / Linux | `mygo.json`、README |
| 定位 | 第三方网易云音乐桌面客户端，AGPL-3.0 | README |
| 前端/后端 | **没有前后端之分**。没有 JS 前端逻辑，`website/` 只是官网（bun workspace） | `package.json` |

### 包结构与体量（`internal/`，按行数排序）

| 包 | 行数 | 文件 | 职责 |
|---|---:|---:|---|
| `internal/app` | 108,977 | 474 | 一切应用层：页面、设置、登录、下载队列、自动化 MCP |
| `internal/player` | 19,114 | 85 | 播放、队列、取流、缓存、淡入淡出、响度、音效 |
| `internal/netease` | 11,353 | 86 | 网易云 API（eapi 加密、登录、歌单、取流、云盘） |
| `internal/local` | 2,080 | 13 | 读本地音频文件的标签 |
| `internal/download` | 1,103 | 6 | 下载落盘与索引 |
| `internal/lyrics` | 1,467 | 11 | LRC / YRC / KRC / TTML 解析 |
| `internal/wordlyrics` | 252 | 2 | **逐字歌词的第二后端**（AMLL → 酷狗） |

`AGENTS.md` 里有作者自己写的 code map（`## Code map`），与我们实测的结构一致，可直接引用：

> - `internal/netease`: the NetEase Cloud Music API (eapi encryption, login, playlists, song URLs, cloud drive).
> - `internal/player`: playback, the queue, streaming and the cache, fades, loudness, the system's media controls.
> - `internal/local`: reading audio files' tags.
> - `internal/app`: everything else, in one package around the `app` struct (`app.go`).

注意 `internal/app` 是**单包 10.9 万行**，`app` 结构体一把梭。这个规模和形态本身就是它无法做多源的直接原因（§7）。

---

## 2. 音源抽象的实际形态：三层事实上的分层

没有接口，但代码事实上分了三层。理解这三层，才能判断"如果要加抽象，接口该切在哪"。

```
internal/app            ← 页面/业务，直接用 netease.Track 和 netease.Xxx() 函数
      │
      ├── internal/player   ← 播放器：只认 netease.Track + netease.Stream
      │        └── var songURL = netease.SongURLContext   （包级变量，唯一的"取流注入点"）
      │
      ├── internal/download ← 下载：直接调 netease.SongURLContext（download.go:115）
      │
      └── internal/netease  ← HTTP + eapi 加密 + JSON → 结构体
```

### 2.1 没有接口，只有包级函数

`internal/netease` 里没有任何 `interface`（除 `auth.go:37` 那个注入用的 `sessionSecrets` 匿名接口）。所有对外能力都是**包级函数**：

```go
// internal/netease/netease.go:617
func SongURLContext(ctx context.Context, id int64, level string) (*Stream, error)

// internal/netease/catalog.go:39
func SearchPage(query string, kind SearchType, limit, offset int) (SearchResult, error)
```

### 2.2 唯一的"注入点"：包级变量

播放器要能换掉取流实现（测试用），用的是把函数存进变量：

```go
// internal/player/player.go:1259
func (p *Player) open(t netease.Track, level string) (*netease.Stream, stream, error) {
	return p.openContext(context.Background(), t, level)
}

var songURL = netease.SongURLContext   // :1263

// lyricsOf fetches a song's lyrics; tests keep it off the network.
var lyricsOf = netease.LyricsWithRoman // :1266
```

这种写法在整个仓库里出现了 **26 次**（`internal/app` 24 次 + `internal/player` 2 次；其中 25 个是"函数变量"，1 个是测试用的 `netease.Track` 常量 `internal/app/ui_download_layout.go:28`），例如：

```go
// internal/app/ui_album.go:14
var albumDetail = netease.AlbumDetail
// internal/app/playlist_order.go:17
var movePlaylistSongs = netease.MovePlaylistSongs
// internal/app/scrobble.go:14
var scrobble = netease.Scrobble
// internal/app/downloads_more.go:62
var searchSongs = netease.Search
// internal/app/playable_recheck.go:16
var privilegeDetails = netease.SongDetails
```

**这是 cloudy 全部的可替换性设计**：不是依赖注入容器，也不是接口，而是"测试时把包级变量换成假函数"。它对单源足够用，对多源完全不够——因为变量类型里写死了 `netease.Track` 和 `netease.Stream`。

### 2.3 统一数据模型 = 网易云 JSON 的结构体

`netease.Track`（`internal/netease/netease.go:55`）不是抽象模型，是**网易云接口字段的原样映射**（json tag 就是网易云的 `ar`/`al`/`dt`/`fee`/`alia`）：

```go
// internal/netease/netease.go:55
type Track struct {
	ID       int64    `json:"id"`
	Name     string   `json:"name"`
	Artists  []Artist `json:"ar"`
	Album    Album    `json:"al"`
	Duration int64    `json:"dt"` // milliseconds
	Fee      int      `json:"fee"`
	Mark     int64    `json:"mark,omitempty"`
	No    Num      `json:"no,omitempty"`
	Cd    Num      `json:"cd,omitempty"`
	Alias []string `json:"alia"`
	Reason string `json:"reason"`
	Privilege *Privilege `json:"privilege"`
	// A podcast's episode plays as a track of its audio...
	ProgramID   int64  `json:"programId,omitempty"`
	PodcastID   int64  `json:"podcastId,omitempty"`
	Description string `json:"description,omitempty"`
	// LocalPath is where a downloaded or otherwise local song is, rather
	// than streamed from NetEase: its cover is a file too, in PicURL.
	LocalPath string `json:"localPath,omitempty"`
}
```

一个结构体承担了三种完全不同的实体：

| 实体 | 怎么表示 |
|---|---|
| 网易云在线歌曲 | `ID > 0`，`ProgramID == 0`，`LocalPath == ""` |
| 播客单集 | `ProgramID > 0`（用 `ProgramID` 而非 `ID` 取流、取评论） |
| 本地/已下载文件 | `LocalPath != ""`（`ID` 可能为 0，也可能有值） |

**判断"这是哪种东西"没有函数，全靠散落各处的字段组合**。`internal/app`（非测试代码）里：`LocalPath` 字段被引用 47 次，其中 `LocalPath == ""` / `!= ""` 的裸比较 27 次，`ProgramID == 0` 15 次，且大量是两者叠加：

```go
// internal/app/playable_recheck.go:27
func looksUnplayable(tr *netease.Track) bool {
	return tr.ID > 0 && tr.ProgramID == 0 && tr.LocalPath == "" && !tr.Playable()
}

// internal/app/ui_wiki.go:32 —— "这首歌有百科页吗"
func wikiShown(tr *netease.Track) bool {
	return tr != nil && tr.ID > 0 && tr.LocalPath == "" && tr.ProgramID == 0
}
```

这就是**没有 tag/union 类型的代价**：实体种类是隐式的，每加一处判断就多一处漏判风险。

---

## 3. 能力差异怎么表达：**不是能力位，是权限字段 + 空值**

cloudy 里没有 `Capabilities()` 之类的东西。能力差异用了三套彼此无关的机制：

### 3.1 会员/版权 → 一个网易云自带的权限结构

```go
// internal/netease/netease.go:86 —— 注释即网易云接口语义
type Privilege struct {
	ID int64 `json:"id"`
	St int   `json:"st"` // below 0: taken down
	Pl int   `json:"pl"` // the best bit rate the listener may play; 0 for none
	Cs bool  `json:"cs"` // the listener uploaded it to their cloud drive
}
```

可播性判断集中在一个方法（这是全仓库唯一接近"能力查询"的东西）：

```go
// internal/netease/netease.go:123
func (t *Track) Playable() bool {
	if t.ProgramID > 0 {
		return true // 单集的音频没有 privilege，能不能放由取流决定
	}
	if t.Privilege != nil {
		if t.Privilege.Cs { return true }
		return t.Privilege.St >= 0 && t.Privilege.Pl > 0
	}
	return t.Fee != 1 && t.Fee != 4  // 1=VIP, 4=付费专辑
}
```

注意这里的**注释就是业务文档**，`St`/`Pl`/`Cs` 是什么全靠注释撑着——因为它是网易云的字段，不是它自己的概念。

### 3.2 音质能力 → 一个字符串数组 + 升降级规则

```go
// internal/netease/netease.go:580
var Levels = []string{"standard", "higher", "exhigh", "lossless", "hires", "jymaster"}

func Lossless(level string) bool {
	return level == "lossless" || level == "hires" || level == "jymaster"
}

// StreamTypes 是播放器接受的容器格式；无损档只接受 mp3/flac/wav
var StreamTypes = []string{"mp3", "flac", "wav", "m4a", "aac", "wma"}
var losslessTypes = []string{"mp3", "flac", "wav"}
```

格式能力是**硬编码的全局白名单**（`:604`、`:741`）：如果网易云回了 `m4a` 而你请求的是 lossless，直接判 `UnsupportedFormatError`，再退到 `exhigh`。这套规则写得非常具体（注释解释了为什么要退），但它是网易云专属知识，塞在 `netease` 包里，别的源没法复用。

### 3.3 功能有无 → UI 层按字段决定显隐

"这首有没有歌词/百科/评论/云盘文件"这类差异，**在 `internal/app` 里用裸字段判断**，没有集中表。例如：

```go
// internal/app/downloads.go:513 —— startDownload：本地文件和播客单集都不下载
func (a *app) startDownload(tr netease.Track) {
	if tr.LocalPath != "" || tr.ProgramID != 0 {
		return
	}
```

搜索页的"类型"也不是能力探测，而是**写死的 6 个 tab**（`internal/app/ui_search.go:26-31`）：单曲 / 歌手 / 专辑 / 歌单 / 用户 / 播客。全部无条件存在，因为只有一个源。

---

## 4. 取流：全仓库设计最扎实的部分

虽然"多源"没有，但"**一个源内部的降级链**"做得相当细。这部分最有借鉴价值。

### 4.1 统一出口 `Stream`

```go
// internal/netease/netease.go:562
type Stream struct {
	URL string `json:"-"`
	// Path is the file the song plays from, a downloaded or the
	// listener's own, or "" for a stream of NetEase's.
	Path  string  `json:"-"`
	Size  int64   `json:"size"`
	Type  string  `json:"type"`  // mp3 / flac ...
	Level string  `json:"level"` // 实际给的档位，可能低于请求的
	Gain  float64 `json:"gain"`
	Peak  float64 `json:"peak"`
}
```

注意 `Path` 字段：**本地文件复用同一个 `Stream` 类型**，只是 `URL` 为空、`Path` 有值。我们做 StreamResolver 时这是同一思路——但它的代价是结构体语义变模糊（`URL` 和 `Path` 二选一，靠约定）。

### 4.2 三级降级链

```
SongURLContext(level)
  ├─ eapiSongURL()                 走 eapi（带登录态，VIP 能放）
  │    └─ 失败且非 context 取消
  ├─ webSongURL()                  eapi 有时对可播歌曲回 -460，退到 web 播放器接口
  │    └─ webErr 是 ErrUnavailable → 直接放弃（不再重试）
  └─ Lossless(level) 且 UnsupportedFormatError → 退到 "exhigh" 再取一次
```

```go
// internal/netease/netease.go:617
func SongURLContext(ctx context.Context, id int64, level string) (*Stream, error) {
	st, err := songURLAt(ctx, id, level)
	if err == nil { return st, nil }
	if Lossless(level) && errors.Is(err, errUnsupportedFormat) && ctx.Err() == nil {
		if fb, fbErr := songURLAt(ctx, id, "exhigh"); fbErr == nil {
			return fb, nil   // 无损拿不到合适容器，退 exhigh MP3
		}
	}
	return nil, err
}
```

**关键设计：降级发生在"格式不兼容"这个具体原因上，而不是"取流失败"上。** 这个区分非常重要（见 §4.4）。

### 4.3 播放器的缓存层级回退

缓存按 `<id>-<level>` 命名，查缓存时会**从请求档位往上扫**（`internal/player/cache.go:95`）：

```go
func (c *Cache) lookup(id int64, level string) (*download, *netease.Stream, bool) {
	at := max(slices.Index(netease.Levels, level), 0)
	for _, lv := range netease.Levels[at:] {   // 请求档位 → 更高档位
		key := cacheKey(id, lv)
		...
	}
}
```

即：你请求 `exhigh`，缓存里已有 `lossless` 就播 `lossless`（更好），而不是重新下载。这是"回退方向与降级相反"的一致处理，很多播放器会在这里出错。

### 4.4 错误分类：临时故障 vs 永久不可播

这是 cloudy 里我认为**最值得抄的一段**，也是我们"无版权 vs 地区限制怎么拆"那个悬而未决问题的现成答案。

```go
// internal/netease/netease.go:533
var ErrUnavailable = errors.New("this song isn't available to stream")

// ErrNoCopyright is ErrUnavailable for a song NetEase has no rights to,
// which no account plays.
var ErrNoCopyright = fmt.Errorf("%w: no copyright", ErrUnavailable)

// StreamError means the address request failed, not that the song cannot play.
type StreamError struct {
	Code  int
	Cause error
	// Song is set when the service answered for the song itself, with no
	// address and no reason: a few retries may get one, endless retries
	// leave the listener stuck on it.
	Song bool
}
```

它的做法是**两层而不是扁平枚举**：

- `ErrUnavailable` = "放不了"，**包含** `ErrNoCopyright`（用 `%w` 包裹，`errors.Is` 双向可用）。上层如果需要细分就 `errors.Is(err, ErrNoCopyright)`，不需要就只判 `ErrUnavailable`。
- `StreamError{Song: true}` = "这次没拿到地址，但**不一定是这首歌的问题**"，重试有限次后放弃。
- 真正的区分点落在**网易云返回码**上（`netease.go:721`）：`404` → `ErrNoCopyright`（网易云确实没版权）；`-110/-10/-100` 之类 → `ErrUnavailable`（账号权限不够）；`0/200` 却没 URL → `StreamError{Song:true}`（可能是抖动，值得重试）。

```go
// internal/netease/netease.go:715
func streamFromSongURLData(code int, d songURLData, level string) (*Stream, error) {
	if len(d.FreeTrialInfo) > 0 && string(d.FreeTrialInfo) != "null" {
		return nil, ErrUnavailable           // 试听片段 = 没有这首歌
	}
	if strings.TrimSpace(d.URL) == "" {
		switch d.Code {
		case 404:
			return nil, ErrNoCopyright
		case 0, 200:
			return nil, &StreamError{Code: code, Song: true} // 值得重试
		}
		return nil, ErrUnavailable
	}
	...
}
```

**对"地区限制"的态度是：它根本不做区分。** 网易云不返回"这是地区限制"这个语义，cloudy 也就不去猜——所有"账号权限不够"合并为 `ErrUnavailable`，UI 统一说"这首歌需要 VIP 才能播放"。这是个务实的答案：**区分不了的东西不要假装区分**。

### 4.5 重试策略写在播放器里，且与错误分类绑定

```go
// internal/player/retry.go:40
const songRetries = 3   // 同一首歌被服务端反复答"无地址"三次后跳过

// :44 unplayable：这首歌永久放不了 → 直接跳下一首
func unplayable(err error) bool {
	var format *UnsupportedError
	if errors.Is(err, netease.ErrUnavailable) || errors.As(err, &format) { return true }
	var api *netease.StreamError
	return errors.As(err, &api) && api.Song
}

// :53 retryWait：指数退避，并区分"该不该等"
func retryWait(err error, retries int) (time.Duration, bool) {
	// 取消 / 不可播 / 格式不支持 → 不等
	// StreamError → 等（但 Song 型重试满 3 次就不等了）
	// HTTP 408/429/5xx → 等；403 → 等（签名 URL 过期，重开拿新的）；其他 4xx → 不等
	// 未知解码错误 → 等 3 次后放弃，避免死循环
	return 500 * time.Millisecond * time.Duration(1<<min(retries, 4)), true
}
```

播放器据此决定**跳过还是停住**（`player.go:1163` 起）：

```go
// Only an unavailable song is skipped. A failed connection or
// cache must not send the listener through the whole queue.
if unplayable(err) && skipped+1 < len(p.order) {
	p.loadSkipping(next, skipped+1, p.playing, 0, direction)
}
```

这句注释本身就是设计原则：**"放不了"要跳，但"没连上"不能跳**——否则一次网络抖动会把整个队列刷掉。

### 4.6 取流入口在播放器里的样子

```go
// internal/player/player.go:1300 —— 顺序即优先级
func (p *Player) openContext(ctx context.Context, t netease.Track, level string) (*netease.Stream, stream, error) {
	if t.LocalPath != "" {
		return openLocal(t.LocalPath, t.Duration)   // 1. 曲库里的本地文件
	}
	if p.LocalFile != nil && t.ID > 0 && t.ProgramID == 0 {
		// 2. 已下载的：从文件放，或从"这页点进来的"也照放；打不开再走网络
		if path := p.LocalFile(t); path != "" {
			if st, s, err := openLocal(path, t.Duration); err == nil {
				return st, s, nil
			}
		}
	}
	// 3. 磁盘缓存
	dl, info, ok := p.Cache.lookup(t.ID, level)
	if ok {
		s, err := openStream(dl, t.Duration)
		if err == nil {
			return info, s, nil
		}
	}
	// 4. 网络
	info, err := songURL(ctx, t.ID, level)
	...
}
```

这里 `p.LocalFile func(t netease.Track) string`（`player.go:48`）是**播放器与"本地文件"唯一的解耦点**：播放器不知道下载索引、曲库扫描，只问一句"这首歌你本地有吗，路径给我"。这是我们 `MusicSource` 里 `LocalFileResolver` 的直接原型。

---

## 5. 支持哪些音源：一个半

| 音源 | 支持程度 | 证据 |
|---|---|---|
| **网易云** | 完整目录 + 取流 + 登录态 + 云盘 + 播客 + 评论 + 私信 | `internal/netease/` 全包 |
| **本地文件** | **只有"读标签 + 按路径放 + 直链"**，无目录树、无专辑/歌手聚合、无搜索 | `internal/local/`（2,080 行）、`player.go:1270 openLocal` |
| 酷狗 | **仅歌词**（KRC 逐字歌词），不是音源 | `internal/wordlyrics/wordlyrics.go:108` |
| QQ / 酷我 / YouTube / Subsonic / Navidrome | **完全没有** | 全仓库 grep 无命中（除酷狗歌词） |

所谓"一半"，指本地文件这条路：

- 有：扫描文件夹、读 MP3/FLAC/M4A/WAV/AIFF/WMA/DSD 标签、内嵌封面、内嵌歌词、`.ncm` 解密密钥读取（`internal/local/ncmkey.go`）、格式白名单（`internal/local/mp4.go:14`）。
- 没有：本地曲库的**检索/分页**——它把所有本地文件一次性读进 `[]download.Item` 缓存成索引，靠文件 ModTime 判断是否重读（`download.Item` 的 `ModTime`/`Tagged`/`Keyed`/`Grouped`/`Numbered` 五个布尔字段就是"上次读到哪一步"的断点续读标记）。**这是"文件系统当数据库"的做法，只适合几千首，不适合几十万首。**

---

## 6. 多源策略：不存在（但有两处"多后端"可以看）

### 6.1 搜索：不聚合，因为只有一个源

`SearchPage(query, kind, limit, offset)`（`internal/netease/catalog.go:39`）打的是 `POST /api/cloudsearch/pc`，6 种类型分 6 次请求（UI 上是 6 个 tab），`Total` 也是各类型相加：

```go
Total: r.SongCount + r.AlbumCount + r.ArtistCount + r.PlaylistCount + r.UserCount + r.PodcastCount,
```

没有任何"聚合多源结果 + 去重 + 合并打分"的代码。

### 6.2 播放失败换源：不存在，只有"同一源内换端点"和"跳过"

- 换端点：eapi → web（§4.2）
- 换档位：lossless → exhigh（§4.2）
- 换不了就跳过：`loadSkipping`（§4.5）
- **没有** "网易云放不了去 QQ 找" 这种跨源回退。

### 6.3 登录态：包级单例，没有任何隔离

```go
// internal/netease/auth.go:21
// The listener's session is NetEase's login cookie, MUSIC_U, which every
// request carries once signed in. The app keeps it in the system's keychain.
```

整个进程只有一份会话（`MUSIC_U` + `__csrf`），存在系统钥匙串；开发版/未签名 macOS 版/Linux 无 Secret Service 时降级写到私有文件（`0600`）。没有"每个源一份凭据"的概念——因为只有一个源。**我们要接 QQ 时，这一块必须从零设计。**

### 6.4 唯一真正的"多后端回退链"：逐字歌词

`internal/wordlyrics` 是全仓库唯一长得像 provider 链的地方（252 行，两个文件）：

```go
// internal/wordlyrics/wordlyrics.go:1
// Package wordlyrics finds word-timed lyrics for songs NetEase has only
// line-timed lyrics of: the AMLL TTML database first, which keys its
// lyrics by NetEase's song IDs, then Kugou's KRC lyrics, matched by the
// song's name, artist and length.
```

```go
// :50 —— 顺序 + 各自的"命中条件" + 返回来源标记
func Find(ctx context.Context, s Song) ([]lyrics.Line, string) {
	if s.ID > 0 {
		if lines, err := amll(ctx, s.ID); err == nil && len(lines) > 0 {
			return lines, "AMLL"
		}
	}
	if s.Name != "" && s.Length > 0 {
		if lines, err := kugou(ctx, s); err == nil && len(lines) > 0 && lyrics.Uneven(lines) {
			return lines, "酷狗"
		}
	}
	return nil, ""
}
```

它做对的几件事，正是多音源该有的：

1. **每个后端有自己的"可用输入"约束**：AMLL 靠 NetEase ID（精确），酷狗靠 `名字+歌手+时长`（模糊）。`Find` 用 `if s.ID > 0` / `if s.Name != "" && s.Length > 0` 显式表达"这个后端我能不能问"。
2. **模糊匹配的质量门槛写死在匹配里**：`pick()`（`:108`）要求同名、时长差 ≤3s、歌手有交集；`fold()` 去掉大小写/空格/标点/括号后内容。
3. **结果质量门槛**：`lyrics.Uneven(lines)` —— 如果每个字均匀分布，说明是假的逐字歌词，"不比网易云的行级好"，直接不采纳。
4. **返回来源标记** `string`，UI 可以显示"来自 AMLL / 酷狗"。
5. **多镜像当一个后端用**：`amllBases` 三个 URL（GitHub + 两个代理），`amll()` 里 5xx/403/429 就换下一个，404 则直接认输（"A 404 from one base is the answer: the others mirror it"）。

这段是全仓库最接近我们 `MusicSource` + `StreamResolver` 思路的代码——**因为歌词恰好跨了两个平台，且字段语义可对齐**。

---

## 7. 量化：单源耦合到底有多深

| 指标 | 数值 |
|---|---:|
| `internal/app` 里 `netease.Xxx` 引用总数 | **2,941** |
| 其中 `netease.Track` | **863** |
| `internal/app` 文件总数 | 474 |
| 引用 `internal/netease` 的文件数 | **275（58%）** |
| `internal/netease` 行数 | 11,353 |

对比一下我们自己的进度（B 批把目录调用从 323 降到 201、涉及文件 41→17）：**cloudy 的对应数字是 2,941 / 275**。这不是"它写得差"，而是"它没打算多源，所以放任耦合"——两种选择都自洽，但不能同时要"低耦合"和"零抽象"。

`LocalPath` 这一类"用空值表示种类"的裸比较，`internal/app` 里 27 处（字段引用共 47 处）；`trackCoverIdentity` 这种"ID 还是路径"的二分缓存键也必须自己处理命名空间：

```go
// internal/app/ui_kit.go:194 —— 缓存键手动区分命名空间
type trackCoverKey struct {
	account int
	id      int64
	local   string
}
func (a *app) trackCoverIdentity(tr *netease.Track) any {
	if tr.ID != 0 { return trackCoverKey{account: a.accountGen, id: tr.ID} }
	if tr.LocalPath != "" { return trackCoverKey{account: a.accountGen, local: tr.LocalPath} }
	return nil
}
```

而"持久化 ID"这一层，命名空间是**用字符串前缀临时拼的**，且只拼在部分地方：

```go
// internal/app/own_covers.go:41
func ownSongKey(path string) string { return "file:" + downloadPathKey(path) }

// internal/app/history.go:48 与 internal/app/listen_report.go:85 各写了一遍
return "file:" + t.LocalPath

// internal/app/own_lyrics.go:25 —— 歌曲自己的歌词 key
func ownLyricsKey(t netease.Track) string {
	switch {
	case t.ProgramID != 0:
		return ""
	case t.ID > 0:
		return fmt.Sprintf("song:%d", t.ID)
	case t.LocalPath != "":
		return ownSongKey(t.LocalPath)
```

**这正是我们要避开的坑**：`Track.ID` 是 `int64`，跨源的 ID 天然会撞（网易云 186016、QQ 也是 186016）。cloudy 的答案是"本地文件用路径、用 `"file:"` 前缀、用 `ID==0` 表示本地"——三种约定并存，靠人记。我们 B 批定下的 "Track ID 带音源命名空间前缀" 是对的方向，cloudy 的反面例子证明了**如果不做，后面每一处持久化 key 都要自己补一次前缀，且必然漏几处**。

---

## 8. 评估

### 8.1 做得好的地方（值得借鉴）

1. **错误分类两层制**（`ErrUnavailable` ⊃ `ErrNoCopyright` + `StreamError{Song}`）。用 `errors.Is` 的包含关系表达"粗粒度统一、细粒度可选"，比扁平错误枚举好扩展。**直接解决我们"无版权 vs 地区限制要不要拆"的问题：先拆成一层 wrap，上层不关心就不关心。**
2. **降级绑在具体原因上**：只有 `UnsupportedFormatError` 才降档位，只有 `StreamError` 才重试，只有 `ErrUnavailable` 才跳歌。三个动作对应三个原因，绝不混用。
3. **"跳歌"与"重试"的边界有明确原则**：网络失败绝不跳歌（否则抖动清空队列），只有"这首歌本身放不了"才跳。
4. **缓存回退方向与降级方向相反**（请求低档位但缓存有高档位 → 用高档位）。
5. **`LocalFile func(Track) string` 这个单函数注入点**：播放器对"本地文件"零知识，只问路径。这是我们 `MusicSource` 里最该保留的形状——**播放器不该知道音源是谁**。
6. **单函数变量做测试缝隙**（26 处）：没有 DI 框架，但测试完全不需要网络。小而有效。
7. **歌词多后端那段**：能力约束、匹配质量门槛、结果质量门槛、来源标记、镜像轮换，五个点齐全，是"多源"的正确骨架。

### 8.2 过度设计 / 明显的坏味道

1. **`netease.Track` 一个结构体三种实体**（在线/播客/本地）。没有 tag union，导致 27 处裸字段比较（`LocalPath` 引用 47 处），且没有任何地方能保证"穷尽了所有种类"。加第四种实体（比如 Subsonic 曲目）时无处下手。
2. **`Stream` 里 `URL` 和 `Path` 二选一**，靠注释约定。`Size`/`Type`/`Level`/`Gain`/`Peak` 对本地文件是硬编的假值（`openLocal` 里 `Level: "exhigh"`，DSD 才改 `hires`）——用音质档位去描述本地文件的格式，语义错位。
3. **`internal/app` 单包 10.9 万行 / 474 文件**。这不是"没时间拆"，是架构选择的后果：既然只有一个源，页面直接调 `netease.Xxx()` 最省事。**规模本身就是耦合的度量**。
4. **格式白名单硬编码在 `netease` 包里**（`StreamTypes`、`losslessTypes`），播放器实际支持的格式又在 `local.Playable()`（`internal/local/mp4.go:14`）里另写一份。两份清单必然漂移。
5. **本地曲库"文件系统当数据库"**：全量扫描进内存 + 5 个布尔字段断点续读。几万首以上会很难看，也没有增量索引/分页。
6. **`var xxx = netease.Yyy` 用了 26 次**：这是"没有接口"的补偿机制。数量本身就是信号——**当你需要 26 个可替换点时，你其实需要的是一个接口**。

### 8.3 如果重来，我会怎么改

按对我们的可操作性排序：

1. **`Track` 拆成 `Track`（统一模型）+ `trackKind` 判别字段**，而不是用 `ID/ProgramID/LocalPath` 的空值组合。判别字段一改，所有 `switch` 都能被编译器检查。
2. **ID 一开始就带源前缀**（`SourceID string` 或 `{Source, NativeID}`），持久化 key 从这一天起就统一。**这是最后悔成本最高的一件事**——事后补前缀要改 history / listen report / cover cache / own lyrics / download index 五处，且没有编译器帮你找漏。
3. **`SongURL` 的返回类型去掉 `Path`**，本地文件走独立的 `OpenLocal(path)`，两者在播放器的 `openContext` 里汇合（cloudy 其实已经这么做了，只是把 `Path` 又塞回 `Stream` 里多余了一道）。
4. **格式能力集中到一处**（谁能解什么码是播放器的事，不是音源的事）。音源只该报"这个 URL 是什么容器"，播放器决定能不能放。
5. **保留错误两层制 + 三动作对应三原因**，这套直接搬。
6. **`LocalFile` 那种"单函数问路径"的注入形状保留**，但升级成接口的一小块（`PathFor(track) (string, bool)`），因为我们要接的不止"下载目录"，还有"已下载"和"曲库扫描"两个来源。
7. **歌词那套多后端骨架，直接提升为多音源骨架**：每源声明"我能被什么输入问到"（ID / 名字+时长）、"我的匹配质量门槛"、"我的结果质量门槛"、返回来源标记。这五点是通用的。

---

## 9. 对我们 `MusicSource` 的直接结论

| 我们的设计点 | cloudy 的答案 | 该学还是该避 |
|---|---|---|
| `MusicSource` 接口 | **没有**，用 26 个包级函数变量代替 | 学它的**注入形状**（单函数/小接口），别学"用变量代替接口" |
| 统一模型 | `netease.Track` 原样映射网易云 JSON | **避**。我们的统一模型必须与任何平台字段解耦 |
| Track ID 命名空间 | 事后用 `"file:"` 前缀补，只补了一半 | **避**，且证明了必须在第一版就做 |
| 能力位 | 无能力位，用 `Privilege`（平台权限）+ 空值 | **学** "权限与能力分开"：可播性是账号维度，能力位是源维度，两者不该混 |
| StreamResolver | `SongURLContext` + 三级降级 + 缓存层级回退 | **学** 全部；补上"跨源回退"这一层 |
| 错误分类 | `ErrUnavailable` ⊃ `ErrNoCopyright` + `StreamError{Song}` | **学**，可直接落地 |
| 换源策略 | 无（只有同源换端点/换档位/跳歌） | 我们要自己设计；它的**"跳歌 vs 重试"原则**可复用 |
| 登录态隔离 | 包级单例 `MUSIC_U`，无隔离 | **避**，我们要按源存 |
| 本地源 | `LocalPath` 塞进 `Track` + 全量扫描索引 | **部分学**（标签解析、格式白名单、`LocalFile` 注入），**避**它的索引模型 |
| Subsonic/Navidrome | 完全没有 | 无参考。它的 `cloud drive`（也是 HTTP 直链 + 非数字 ID）是最接近的结构，见 `internal/netease/cloud.go:110 cloudItem.track()` |

`cloudItem.track()` 值得一提：云盘文件也是"非数字 ID 或 ID 与歌曲不同、直链、不受版权限制"，它用一个 `func (it cloudItem) track() Track` 适配器把云盘项转换成统一 Track，并**伪造了一条 `Privilege{Pl: 320000, Cs: true}`** 让上层认为它可播：

```go
// internal/netease/cloud.go:110
func (it cloudItem) track() Track {
	t := it.Song
	if t.ID == 0 { t.ID = it.SongID }
	if t.Name == "" { t.Name = it.SongName }
	...
	t.Privilege = &Privilege{ID: t.ID, Pl: pl, Cs: true}
	return t
}
```

这是**"用适配器把异构源压进统一模型"的最小可行形态**——也正是我们接 Subsonic 时会做的事。它的缺陷是：伪造 `Privilege` 意味着"能力/权限"和"源的真实属性"混在一个结构里，到了多源场景会立刻暴露（Subsonic 没有 `Privilege` 这个概念）。

---

## 附：本次调研未能确认的点

- 仓库没有架构文档描述"为什么不做多源"，`AGENTS.md` 只有 code map 与协作规范。**是否曾计划过多源，无从得知**（未读 issue/PR 历史，只读了代码）。
- 未运行程序，播放器行为（如 403 时重开取流的实际效果）全部来自代码阅读与注释，未做运行时验证。
- `internal/netease` 的 eapi 加密细节未展开（与音源抽象无关）。
