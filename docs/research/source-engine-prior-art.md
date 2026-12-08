# 第三方音乐客户端的「多音源抽象」横向调研

> 调研问题：别人怎么把「网易云 / QQ / 本地 / Subsonic」放进同一套接口，为我们 `internal/source` 的引擎设计做对照。
> 方法：`git clone --depth 1` 各仓库后读源码。下文所有路径、行号、行数统计都来自下表锁定的 commit，不是印象。
> 核对日期：2026-12-08。

| 对象 | 仓库 | commit | 版本 | 最近提交 |
|---|---|---|---|---|
| YesPlayMusic | `qier222/YesPlayMusic` | `a242b7b` | 3.1.1 | 2026-12-06 |
| Listen1（桌面壳） | `listen1/listen1_desktop` | `bbc3865` | 2.33.0 | 2025-06-17 |
| Listen1（本体，子模块） | `listen1/listen1_chrome_extension` | `3f24efa` | 2.33.0 | 2025-06-17 |
| SPlayer | `imsyy/SPlayer` | `40d9ec6` | 3.1.1 | 2026-06-10 |
| MoeKoeMusic | `MoeKoeMusic/MoeKoeMusic` | `da49f06` | 1.7.2 | 2026-12-05 |
| lx-music-desktop | `lyswhut/lx-music-desktop` | `84b4638` | 2.12.7 | 2026-11-28 |
| Feishin | `jeffvli/Feishin` | `1ebd61b` | 1.17.0 | 2026-11-30 |
| Navidrome | `navidrome/navidrome` | `a7269e6` | — | 2026-12-07 |

**Listen1 的坑先说**：`listen1_desktop` 只是一个 Electron 壳（`app/` 下 3 个 js，176K），本体是子模块 `app/listen1_chrome_extension`，默认不 checkout。所以 Listen1 的实际调研对象是 `listen1/listen1_chrome_extension`。

---

## 0. 结论先行

按「有没有音源接口」排一条光谱，我们正好落在中间偏右（有接口、有 registry、有统一模型），这既有好处也有代价：

```
MoeKoeMusic ── SPlayer ── Listen1 ── lx-music ── Feishin ── YesPlayMusic
   无抽象      单源+竖井   查表+鸭子类型  source判别式  types+normalize  插件制+ops子集
```

四条最重要的发现：

1. **没有任何一家是「先设计好统一模型再写第一个源」的。** 唯一「统一模型干净」的 YesPlayMusic 是 v3 从 Vue 重写成 Flutter、并且**把内置音源整个删掉**换来的；lx 是统一模型只留 6 个顶层字段 + 每源 `meta` 扩展；SPlayer 就是「把网易云模型当统一模型」然后被 Subsonic 逼出 `originalId`/`serverType`/`type: "streaming"` 三个补丁。
2. **「仅取流源」在别人那里不是一个类型，是一个用法。** Listen1 的 kuwo/qq/migu 是完整 provider，只是被换源逻辑当取流器用；真·只有一条能力的服务（SPlayer 的 QQ 歌词匹配）被做成 66 行的独立小模块，根本不进音源体系。**没有一家给「只有 stream 的源」写空实现。**
3. **换源匹配是独立一层，不属于音源接口。** lx 的 `findMusic`（`src/renderer/utils/musicSdk/index.js:75-176`）是全行业最认真的一份：时长 ±5s 容差、版本字符一致性、多歌手排序、9 级优先级。Listen1 只做字符串全等，代码里自己留了两个 TODO。
4. **Subsonic 没有「音质档位」，只有「转码请求」。** 服务端（Navidrome `server/subsonic/stream.go:19-40`）自己决定转不转码，客户端只能从列表元数据（suffix/bitRate/samplingRate/bitDepth）**推断**档位。这直接影响我们 Subsonic 适配器的设计——见 §3.3。

---

## 1. 对比总表

| 对象 | 音源抽象 | 注册方式 | 多源策略 | 音质协商 | 本地/自建源 | 音源相关规模 |
|---|---|---|---|---|---|---|
| **YesPlayMusic** 3.1.1 | **有**：`abstract class Source`，44 个 `Op` 名；不支持的方法基类默认 `throw unsupported`；`Set<String> ops` 声明子集 | 运行时加载 **JS 插件**（每个插件独立 isolate + QuickJS），另有一个进程内 `LocalSource` | **单源**：只用当前激活源做目录；**不做跨源换源** | 请求带 `quality: standard\|high\|lossless`，源返回「最接近的」；`AudioStream` 回带实际 `quality`/`bitRate` | `LocalSource extends Source`，`stream()` 返回 `file://` | `lib/music` 13 文件 4031 行；`lib/plugin` 12 文件 4741 行（全 App 124 文件 93552 行） |
| **Listen1** 2.33.0 | **有**（鸭子类型）：每个源一个 class，同名静态方法；无 interface 声明 | 编译期 `PROVIDERS` 数组，手工登记 10 条 | **聚合搜索**（`allmusic` 轮询交错）+ **播放失败自动换源**（默认 `kuwo/qq/migu`） | 无协商：`bootstrap_track(track, ok, fail)` 无 quality 入参，只回 `bitrate` | `localmusic` provider：把自己伪装成一个歌单 | `js/provider/` 9 文件 5257 行（最大 netease 962、migu 921、qq 867） |
| **SPlayer** 3.1.1 | **无统一接口**：主目录单源（网易云 API）；流媒体三套各写一遍，`index.ts` 只做 `export * as` | 运行时 `if/else` 分派 + 按目录约定 | 单源主目录；QQ 只做**歌词**兜底；流媒体与主库物理隔离 | 列表元数据**推断**档位（`inferQuality`）；取流不带 quality 参数 | 本地歌单 store（323 行）+ 流媒体竖井 | `src/api` 19 文件 3407 行（其中 `streaming/` 1656 行） |
| **MoeKoeMusic** 1.7.2 | **无**：纯网易云，API base 可配置 | 无 | 单源，原始 JSON 透传 | 无（服务端决定） | 无 | 零抽象；`src` 81 文件 34187 行全部面向单源 |
| **lx-music** 2.12.7 | **半有**：每源一个模块，按 `source: 'kw'\|'tx'\|'wy'…` 字符串索引；接口靠约定 | 集中 `sources` 对象手工登记（kw/kg/tx/wy/mg/bd/xm） | **聚合搜索 + 失败自动换源**，换源匹配独立成层 | 曲目携带 `meta._qualitys` **可用档位表** + 用户偏好**向下查找**；源回带实际档位 | `local` 是一种 source，但**取流借用在线源** | `musicSdk` 88 文件 11394 行 + `core/music` 941 行 |
| **Feishin** 1.17.0 | **无统一接口**：每服务器一套 `*-types.ts` + `*-normalize.ts`，但**输出同一个 app 模型** | 运行时按 `server.type` 分派；对象带 `_serverId` | 单服务器（一次连一个） | **服务端决定**：传 `maxBitRate`/`format`；OpenSubsonic `transcodeDecision` 扩展优先，失败一律回直连 | 原生支持（它本身就是 Subsonic/Navidrome 客户端） | `src/shared/api` 8 文件 5241 行 |
| **Navidrome** | 服务端视角：**核心模型 + 两个 API facade** | — | 单库 | 服务端 `transcodeDecision.ResolveRequest` | 它就是自建源本体 | `server/subsonic` 41 文件 11729 行；`server/nativeapi` 28 文件 5382 行 |

---

## 2. 逐个对象

### 2.1 YesPlayMusic 3.1.1 —— 把内置音源整个删掉，全变插件

这是本次调研里**架构最激进、也最干净**的一家，而且变化就发生在最近（2026-12-06）。

`AGENTS.md` 第 8 行原文：

> The app has no built-in online source: everything online comes from plugins. New source ops go in `lib/music/source.dart` (`Op` + `Source`), `lib/plugin/plugin_source.dart` (`_known` + override), models in `lib/music/models.dart`…

仓库已经**不是 Vue 了**，是 Flutter/Dart（`pubspec.yaml`、`lib/`、`analysis_options.yaml`），根目录没有 `src/provider/`。v2 时代的 `src/provider/netease.js` 结构在 depth-1 克隆里不可见，**未确认**。

**音源怎么抽象**（`lib/music/source.dart`，300 行）

- `abstract final class Op`（:44）——不是接口，是一张**方法名字符串表**（44 个：`search`、`stream`、`album`、`liked`、`trackMenu`、`scrobble`…）。
- `abstract class Source`（:92）——所有方法都有默认实现，默认实现统统是：

```dart
Never _no(String op) => throw SourceError(SourceErrorKind.unsupported, …);  // :114
```

- 子类**只覆盖它支持的方法**，并把方法名登记进 `Set<String> get ops`（:97）；调用方用 `bool can(String op)` 先问再用。
- 能力还能**从实现推断**：`Set<SearchKind> get searchKinds`（:103-111）在 `info.searchKinds` 为空时，按「有没有导出 `album`/`artist`/`playlist`」推出支持的搜索类别。

这就是「空实现 + ops 子集」的成熟形态——注意 Go 做不到一样的事：Go 的接口是结构化的，一个类型要满足 `MusicSource` 就得实现全部方法，只能返回 `CodeUnsupported`。**我们的 `MusicSource` 有 23 个方法，酷我适配器要写 22 个 `return nil, CodeUnsupported`**。见 §3.2。

**统一模型**（`lib/music/models.dart`，1037 行）

`Track`（:144）字段：`id, name, source, artists, album, duration, url, unavailable, showId, description, published, added`。三个细节：

- `final String source` + `String get key => '$source:$id'`（:181）——命名空间是**对象上的一个字段**，不是外面的 `Ref`。
- **`unavailable: bool`**（:153）——「能不能播」压成一个 bool，不上 `privilege/fee/st`。
- **`showId`**（:175）——注释原文「Podcast episodes are Tracks too.」节目就是 Track，用一个可选 id 表示，**不引入第二种类型**。
- 模型里**没有** `raw` / `extra` / `meta` 扩展位——它是真的不要源私有字段。

**取流模型**（`AudioStream`，:742）——和我们的 `StreamInfo` 高度同构：

```dart
final String url;            // http(s):// or file://
final String type;            // mp3, flac, ogg, wav, m4a, aac…
final String quality;
final int bitRate, size;
final double peak, gain, albumPeak, albumGain;  // ReplayGain，0 = 没有
final Map<String, String> headers;
```

连 ReplayGain 双字段（gain/peak + album 版）都有，注释还写明「文件里的 ReplayGain 标签优先，这里是给标签丢失的流用的，比如服务端转码」。**这直接印证我们 `StreamInfo.Gain/Peak` 放在流上而不是走私有通道是对的。** 它没有 `ExpiresAt`。

**本地源怎么接**（`lib/music/local/local_source.dart`，889 行）

```dart
class LocalSource extends Source {            // :79
  @override final Set<String> ops = const {   // :90
    Op.home, Op.search, Op.library, Op.album, Op.artist, Op.lyrics, Op.stream,
  };
```

`stream()`（:428-440）直接返回 `Uri.file(id).toString()`，`quality: 'lossless'`，`size: File(id).lengthSync()`。**本地源就是 Source 的一个普通实现，7 个 op 而已。**

**自建源怎么接**：靠一个 op 的语义分化——`library()` 的注释（`source.dart:151`）原文：

> Only for sources where "the whole library is the user's", like self-hosted servers and local music; streaming sources represent the library with liked and savedAlbums.

即：同一个 `library` op，自建源表示「整个库」，流媒体源用 `liked`+`savedAlbums` 表示。**没有为自建源加新方法，只在文档里说清语义。**

**插件 = 一个 Source**（`lib/plugin/plugin_source.dart`，969 行）：插件跑在自己的 isolate 里，`PluginSource` 把 Source 方法翻译成插件调用，再把 JSON 转成模型。`docs/plugins.md` 里的最小插件只导出两个函数：

```js
export async function search({ query }) { … }
export async function stream({ id }) { return { url: …, type: "mp3" }; }
```

→ **「只有 search + stream 的源」是官方支持的一等公民**，模板就是它。

---

### 2.2 Listen1 2.33.0 —— PROVIDERS 表 + 2 字符前缀 ID + bootstrap 换源

**注册方式**（`js/loweb.js:4-75`）：一个手工数组，**能力位是数组里的布尔字段**：

```js
const PROVIDERS = [
  { name: 'netease', instance: netease, searchable: true,  support_login: true,  id: 'ne' },
  { name: 'xiami',   instance: xiami,   searchable: false, hidden: true,          id: 'xm' },
  { name: 'qq',      instance: qq,      searchable: true,  support_login: true,  id: 'qq' },
  { name: 'kugou',   instance: kugou,   searchable: true,  support_login: false, id: 'kg' },
  { name: 'kuwo',    instance: kuwo,    searchable: true,  support_login: false, id: 'kw' },
  { name: 'bilibili',…  id: 'bi' }, { name: 'migu',… id: 'mg' }, { name: 'taihe',… id: 'th' },
  { name: 'localmusic', instance: localmusic, searchable: false, hidden: true, support_login: false, id: 'lm' },
  { name: 'myplaylist', instance: myplaylist, searchable: false, hidden: true, support_login: false, id: 'my' },
];
```

三个筛选函数（:81-100）：`getAllProviders()` = `!hidden`（进可切换列表）、`getAllSearchProviders()` = `searchable`（参与聚合搜索）、`getProviderByItemId(id)` = `PROVIDERS.find(i => i.id === id.slice(0, 2))`。

**`hidden: true` 就是我们「酷我/YouTube 不进可切换列表」要的东西**——它是同一张表上的一个字段，不是另一个接口。

**ID 命名空间**：前缀直接粘进 id 字符串。track 形如（`js/provider/netease.js:249-259`）：

```js
{ id: 'netrack_<sid>', title, artist /* 单字符串！ */, artist_id: 'neartist_<aid>',
  album, album_id: 'nealbum_<alid>', source: 'netease', source_url, img_url }
```

所以每个服务方法第一件事都是 `getProviderByItemId(id)` → 砍前 2 字符路由。**代价**：前缀只有 2 字符 → 上限 100 个源；且不同类型的对象（track/artist/album）要靠 `netrack_` / `neartist_` 前缀再切一层，字符串解析规则散落在各 provider 里。

**多源策略**

- 聚合搜索（:122-155）：`source === 'allmusic'` 时 `async.parallel` 打所有 searchable 源，然后**按结果下标轮询交错**合并（不是按相关度排序），`total` 硬编码 1000。
- 播放失败换源（:340-403）：

```js
function failureCallback() {
  if (localStorage.getObject('enable_auto_choose_source') === false) { playerFailCallback(); return; }
  const trackPlatform = getProviderNameByItemId(track.id);
  const failover_source_list = getLocalStorageValue('auto_choose_source_list', ['kuwo','qq','migu'])
                                 .filter(i => i !== trackPlatform);
  // 对每个源：search `"${title} ${artist}"`，找 title 与 artist 全等的条目，再 bootstrap_track 拿 url
}
```

代码里自己留了两个 TODO：`// TODO: better query method`、`// TODO: better similar compare method (duration, md5)`。**只比字符串全等**——同名不同版本、合唱写法不同（"A/B" vs "A、B"）全部匹配失败。

**音质**：`bootstrap_track` 没有 quality 入参，只回 `{url, bitrate, platform}`。音源自己定档，客户端只读结果。**没有任何协商**。

**本地源**（`js/provider/localmusic.js`，180 行）：**把自己伪装成一个歌单**：

```js
const defaultLocalMusicPlaylist = { tracks: [], info: { id: 'lmplaylist_reserve', title: '本地音乐', … } };
class localmusic {
  static show_playlist(url, hm) { return { success: fn => fn({ result: [] }) }; }  // 空
  static lm_get_playlist(url)  { … localStorage.getObject(list_id) … }             // 真数据
  static lm_album(url)  { … 从假歌单里按 album 过滤 … }
```

`hidden` + 不 `searchable`，但**接口上跟网易云长得一模一样**。

---

### 2.3 SPlayer 3.1.1 —— 网易云形状的「统一模型」+ 流媒体独立竖井

**这是「统一模型上得太早且太像第一个源」最典型的样本。**

`src/types/main.ts:61-120` 的 `SongType`：

```ts
export type SongType = {
  id: number;                                    // ← 数字！Subsonic 的字符串 ID 无处安放
  name: string; artists: MetaData[] | string; album: MetaData | string;
  dj?: DjData;                                   // ← 网易云电台
  originCoverType?: number; alia?: string;       // ← 网易云专有
  free: 0 | 1 | 4 | 8;                           // ← 网易云 privilege 语义（VIP/购买/免费低音质）
  mv: number | null;                             // ← 网易云 MV id
  pc?: boolean;                                  // ← 网易云云盘
  quality?: QualityType;
  type: "song" | "radio" | "streaming";          // ← 后来打的补丁
  streamUrl?: string;                            // ← 补丁
  originalId?: string;                           // ← 补丁：流媒体的原始 ID
  serverType?: "navidrome" | "jellyfin" | "subsonic" | "opensubsonic" | "emby";
  serverId?: string;
  source?: "streaming";                          // ← 补丁
};
```

于是 Subsonic 适配器只能做两件难看的事（`src/api/streaming/subsonic.ts`）：

1. **把字符串 ID 哈希成数字**（:120-131）：

```js
const stringToNumericId = (id: string): number => {
  let hash = 0;
  for (…charCodeAt…) { hash = (hash << 5) - hash + char; hash = hash & hash; }
  return Number(`1002${Math.abs(hash)}`);
};
```

   然后 `convertSubsonicSong`（:239）里 `id: stringToNumericId(song.id), originalId: song.id, free: 0, mv: null`。**哈希有碰撞可能，且 id 不可读。**

2. **伪造网易云字段**：`free: 0`、`mv: null`、`type: "streaming"`、`source: "streaming"`。

**抽象层面**：`src/api/streaming/index.ts` 全文只有 10 行，就是 `export * as subsonicApi from "./subsonic"` 之类的重导出——**没有共享接口**。三个服务器类型各写一遍，`subsonic.ts` 563 行 / `emby.ts` 546 行 / `jellyfin.ts` 537 行，近乎重复。分派靠 if-else，`src/stores/streaming.ts` 里 23 处（`grep -c 'type === "jellyfin"\|type === "emby"'`）：

```
:156,168  if (config.type === "jellyfin") … else if (config.type === "emby") …
:216,271,307,340,369,398,424,446,476,497,499,524 …（同类三元链条反复出现，以下省略）
```

**音质**：`inferQuality(song)`（`subsonic.ts:133-159`）从列表元数据推断档位——`samplingRate>=96000 && bitDepth>=24` → HiRes；`suffix ∈ {flac,ape,wav,aiff,alac,dsd,dsf,dff}` → SQ；`bitDepth>=16` → SQ；`bitRate>=320` → HQ；`>=192` → MQ；否则 LQ。**取流完全不带 quality 参数**（`getStreamUrl` :112 只有 `{id}`）。

**QQ 音乐在这里不是音源**：`src/api/qqmusic.ts` 66 行，只有一个 `qqMusicMatch(keyword)`，注释「QQ 音乐模糊匹配歌词」，只被 `LyricManager.ts:1` 和 `DownloadManager.ts:7` 引用。**只有一条能力的服务 → 独立小模块，不进音源体系。**

---

### 2.4 MoeKoeMusic 1.7.2 —— 没有抽象，单源透传（对照基线）

- 唯一的「可配置」是 API base url（`src/utils/apiBaseUrl.js`）：`VITE_APP_API_URL || 'http://127.0.0.1:6521'`，用户可在设置里改，存 `localStorage.settings.apiBaseUrl`。这是**换后端，不是换音源**。
- `grep -rln "kuwo\|QQ音乐\|qqmusic\|bilibili" src` → **0 命中**。全仓库只有一个源。
- `plugins/extensions/` 目录里只有一个 README。
- **原始网易云字段直接漏进 UI**：`src/views/PlaylistDetail.vue:195` 用 `item.privilege == 10` 判断显示 VIP 角标；`:451` `privilege: track.privilege || 0`；`:478` `privilege: track.copyright?.privilege || 0`；`src/views/Home.vue:131` 调 `/privilege/lite`。

这是**我们现在的状态**：`catalogTrack = netease.Track`，页面读 `tr.ProgramID`。

---

### 2.5 lx-music 2.12.7 —— `meta` sidecar + 音源×API 二维 + 换源匹配器

**这份是「统一模型 + 私有字段 sidecar」最成熟的正例**，直接回答我们的问题 1。

**模型**（`src/common/types/music.d.ts`）：

```ts
interface MusicInfoMetaBase {
  songId: string | number   // 歌曲ID，mg 源为 copyrightId，local 为文件路径  ← 一个字段三种语义
  albumName: string
  picUrl?: string | null
  toggleMusicInfo?: MusicInfoOnline | null   // 换源换到了谁
}
interface MusicInfoMeta_online extends MusicInfoMetaBase {
  qualitys: MusicQualityType[]
  _qualitys: _MusicQualityType    // 可用档位表（下划线 = 内部缓存）
  albumId?: string | number
}
interface MusicInfoBase<S = LX.Source> {
  id: string; name: string; singer: string; source: S; interval: string | null
  meta: MusicInfoMetaBase          // ← sidecar
}

// 每源扩展，用 source 判别
interface MusicInfoMeta_kg extends MusicInfoMeta_online { hash: string; albumAudioId?: string }
interface MusicInfoMeta_tx extends MusicInfoMeta_online { strMediaMid: string; albumMid?: string; id?: number }
interface MusicInfoMeta_mg extends MusicInfoMeta_online { copyrightId: string; lrcUrl?; mrcUrl?; trcUrl? }
interface MusicInfoMeta_local extends MusicInfoMetaBase  { filePath: string; ext: string }

type MusicInfoOnline = MusicInfo_online_common | MusicInfo_kg | MusicInfo_tx | MusicInfo_mg
type MusicInfo = MusicInfoOnline | MusicInfoLocal
```

顶层只有 6 个字段，**所有「取流必需的私有 id」全在 `meta` 里**：酷狗的 `hash`、QQ 的 `strMediaMid`、咪咕的 `copyrightId`。注意它们是**闭集里的具体类型**（TS discriminated union），不是 `Record<string, any>` —— 每个源扩展都得显式写出来，编译期可查。

**关键：round-trip。** `src/common/utils/tools.ts`

- `toNewMusicInfo(old)`（:3）：源原生 → 统一。里面 `switch (oldMusicInfo.source)`（:35-50）把私有 id 拷进 `meta`；酷狗还顺手拼了新 id：`newInfo.id = oldMusicInfo.songmid + '_' + oldMusicInfo.hash`。
- `toOldMusicInfo(minfo)`（:58）：统一 → 源原生。同样的 `switch (minfo.source)` 把私有 id 从 `meta` 里捞出来。

所以 `musicSdk[source].getMusicUrl(toOldMusicInfo(mi), quality)`（`core/music/utils.ts:309`）——**每个源适配器只吃自己原生形状，永远不读别人的字段；队列里只存统一模型，重启后还能取流。**

**注册**（`src/renderer/utils/musicSdk/index.js:12-60`）：一个手工对象 `{ sources: [{name, id}], kw, kg, tx, wy, mg, bd, xm, init(), supportQuality, searchMusic(), findMusic() }`。source 代号是 2 字母（kw/kg/tx/wy/mg/bd/xm），和 Listen1 同思路但更短、判别式更明确。

**一个额外的维度**：音源 × **API 提供者**（`src/renderer/utils/musicSdk/api-source.js`，40 行）。`apiSource` 是用户设置，键形如 `${apiId}_api_${source}`，还有 `userApi.apis[source]` 走「用户自定义源」脚本。`supportQuality[apiId]` 按 API 提供者声明每源支持的档位。`api-source-info.ts` 里这张表当前整段被注释掉了（内置接口即默认）。**我们不需要这个维度，但「档位支持表是数据、不是代码」这个思路值得记。**

**换源**（`core/music/utils.ts`）：

```ts
handleGetOnlineMusicUrl({musicInfo, quality, onToggleSource, isRefresh, allowToggleSource})  // :291
  → try  musicSdk[source].getMusicUrl(toOldMusicInfo(mi), targetQuality)
  → catch:
      if (!allowToggleSource || err.message == requestMsg.tooManyRequests) throw err   // 限流不换源！
      onToggleSource();
      getOtherSource(musicInfo).then(list => getOnlineOtherSourceMusicUrl({musicInfos: list, retryedSource: [source]}))
```

注意两个细节：**限流错误不换源**（换源只会更快被限），以及 `retryedSource` **已试集合**（`getOnlineOtherSourceMusicUrl` :237 里 `while (musicInfo = list.shift()) { if (retryedSource.includes(...)) continue; … }`）防止 A→B→A 死循环。

匹配器 `findMusic`（`index.js:75-176`）的规则，值得逐条抄：

| 步骤 | 做法 |
|---|---|
| 召回 | `searchMusic({name, singer})` → 对所有源（排除自己 + 排除 xm）搜 `` `${name} ${singer}` ``，`limit: 25`，并行走 |
| 归一 | `trim` → 去标点（`\s ' . , & " 、()（）` 等一长串）→ 小写 |
| 多歌手 | 按 `、&;；/,，|` 拆开 → `localeCompare` 排序 → 再拼回，消除顺序差异 |
| 时长 | `Math.abs(fInterval - intv) <= 5`（秒级 ±5） |
| 版本 | `versionChars` 逐字符一致性检查（防止 原版↔伴奏/live/remix 串），`versionChars.ts` |
| 排序 | 9 级优先级：`name+singer+interval` > `name+singer+album` > `name+singer` > `name+interval` > `singer+interval` > `interval` > `name` > `singer` > `album` |

**音质**（`core/music/utils.ts:223-235`）：

```ts
getPlayQuality(pref, musicInfo): Quality {
  // 从用户偏好档位开始，沿 TRY_QUALITYS_LIST 向下找第一个
  // 「曲目说它有」（musicInfo.meta._qualitys[q]）且「这个源允许」（qualityList.value[source]）的档位
}
```

即：**曲目自带可用档位表 + 用户偏好 + 向下查找**。源还能回一个跟请求不同的 `type`，客户端记录实际值。这是我们 `AllowQualityFallback` 布尔位想解决但更细的方案。

**三分支分派**（`core/music/index.ts`）：`'progress' in musicInfo ? download : musicInfo.source == 'local' ? local : online`。

**本地源的反向用法**（`core/music/local.ts`，169 行 + `getOnlineOtherSourceMusicUrlByLocal`）：本地文件**没有可播 url 时去找在线源**；还会把 `Artist - Title` 形式的文件名拆开重试，或把 name/singer 对调重试。**本地源当在线源的用户，方向跟我们相反，但说明「local 只是又一个 source」在实现上是成立的。**

---

### 2.6 Feishin 1.17.0 —— 每服务器 types + normalize，能力由版本表推导

**结构**（`src/shared/api/`，8 文件 5241 行）：

```
subsonic/subsonic-types.ts   1025 行   ← 忠实映射服务端 JSON（zod schema）
subsonic/subsonic-normalize.ts 518 行  ← → 统一 app 模型
navidrome/navidrome-types.ts   942 行 / navidrome-normalize.ts 627 行
jellyfin/jellyfin-types.ts     991 行 / jellyfin-normalize.ts  509 行
utils.ts 583 行
```

**「透传原始结构 + 每服务器一个 normalizer」** 的清晰分层：types 不做妥协，normalize 承担全部适配。

**ID**：`id: item.id.toString()`（`subsonic-normalize.ts:228` 等多处）——**原样保留不透明字符串**，命名空间靠对象上多一个字段 `_serverId: string`（`src/shared/types/domain-types.ts:176, 226, 284, 314, 355, 394` 每个域对象都有）。这等价于我们的 `Ref{Source, ID}`，只是摊平成两个字段。

**规范化模型的代价**：一个模型要覆盖三个服务器，所以大量字段是 `null`/常量。`normalizeSong` 里 `bitDepth / blurHash / codec / comment / compilation / container / genre …` 一长串，都是为了「字段都在、值可能没有」。**它还映射了 ReplayGain**：`gain: {album, track}` / `peak: {album, track}`（来自 `item.replayGain`）——又一次印证 Gain/Peak 属于流/曲目模型。

**取流 + 音质**（`src/renderer/api/subsonic/subsonic-controller.ts:1973-2060`）：

```ts
const streamUrl = `${server?.url}/rest/stream.view?id=${id}&v=1.13.0&c=Feishin&${server?.credential}`;
if (transcode)            return appendTranscodeParams(streamUrl, format, bitrate);  // 用户显式要求
if (skipAutoTranscode)    return streamUrl;                                          // mpv 能解一切
if (hasFeature(server, ServerFeature.OS_TRANSCODE_DECISION)) {
   const td = await getTranscodeDecision({directPlayProfiles, transcodingProfiles, …});
   if (!td || td.status !== 200) return streamUrl;      // 任何失败 → 直连
   if (td.transcodeDecision.canDirectPlay) return streamUrl;
   … buildGetTranscodeStreamUrl(server, {transcodeParams: td.transcodeParams})
}
return streamUrl;
```

三点：**鉴权在 query 里**（`${server?.credential}` 直接拼 URL）；**转码决策交给服务端**（OpenSubsonic 扩展）；**每一层失败都回退直连**，绝不因为协商失败就没法播。

**能力位从版本推导**（`src/shared/api/utils.ts:46` + `getFeatures`）：`versionInfo` 是一张**按版本降序**的表，`getFeatures(versionInfo, version)`（:92） 取第一个匹配的版本，「该版本之后的能力全部算支持」。`hasFeature(server, f)` 只是查 `server.features[f]`。**能力是数据 + 探测结果，不是编译期常量。**

**UI 的服务器差异用「表」而不是 if-else**：例如 `list-sort-by-dropdown.tsx:354` `[ServerType.NAVIDROME]: [...]`，`list-filters.tsx:186` 同构。**能力差异落在查表，不落在分支。**

---

### 2.7 Navidrome —— 核心模型 + 双 API facade（作为「自建源本体」参考）

- `server/subsonic/`（41 文件 11729 行）是 Subsonic 兼容 facade；`server/nativeapi/`（28 文件 5382 行）是自己的 JSON API；两者都读同一套 `model/` 和 `persistence/`。**同一核心，两个协议外壳**。
- **核心模型 ID 就是 `string`**：`model/album.go:19` `ID string \`db:"id" json:"id"\``。全库没有「字符串 ID 要变成数字」的问题。
- `/rest/stream`（`server/subsonic/stream.go:19-40`）：

```go
id, err := p.String("id")
maxBitRate := p.IntOr("maxBitRate", 0)
format, _ := p.String("format")
timeOffset := p.IntOr("timeOffset", 0)
mf, err := api.ds.MediaFile().Get(ctx, id)
streamReq := api.transcodeDecision.ResolveRequest(ctx, mf, format, maxBitRate, timeOffset)
stream, err := api.streamer.NewStream(ctx, mf, streamReq)
```

**服务端拿 `maxBitRate`+`format` 自己决定转不转码**，客户端拿不到「档位」这个信息。转码逻辑在 `server/subsonic/transcode.go`（449 行）。

---

## 3. 用我们的三个问题做对照

我们的现状（`internal/source`）：`MusicSource` 23 个方法 + 能力位 + `Registry` 懒加载；`internal/app/catalog.go` 的门面把 `catalogTrack` 别名成 `netease.Track`（69 处 `catalog*` 别名）。

量化一下我们不和网易云脱钩的成本（`grep --include=*.go internal`）：

| 符号 | 引用数 | 涉及文件 | 分布 |
|---|---:|---:|---|
| `netease.Track` | 341 | 80 | 全 app |
| `Privilege` | 68 | 11 | **46 处已在适配器内**（`internal/netease` 23、`internal/source/netease` 16、`map.go` 7），漏到 app 的只有 `catalog_registry` 4、`unlock`/`comments`/`shuffle` 各 1 |
| `ProgramID` | 75 | 12+ | **全在 app 层**（`ui_like` 最多、`ui_pages`、`ui_nowplaying`、`captions`、`ui_phone_player`…） |
| `Creator.UserID` | 5 | — | 播客宿主/评论作者 |

→ **结论：真正难的只有 `ProgramID`（= 播客/节目语义），`Privilege` 基本已经被关在适配器里了。** 这个判断比「统一模型要不要上」这种抽象问题更能指导排期。

### 3.1 统一模型该什么时候上？

**先看别人怎么逐步脱钩的**

| 做法 | 谁 | 具体机制 |
|---|---|---|
| 推倒重写 | YesPlayMusic v3 | 换成 Flutter + 删掉内置音源，私有字段直接不存在；源私有**动作**变成 op（`trackMenu`/`menuAction`，`models.dart:961` 有 `TrackMenu` 模型） |
| sidecar + round-trip | lx-music | 顶层 6 字段 + 每源 `meta` 闭集扩展；`toNewMusicInfo`/`toOldMusicInfo` 让适配器只吃原生形状 |
| 反向教训 | SPlayer | 网易云形状当统一模型 → Subsonic 只能哈希 id + 伪造 `free: 0` |
| 原地不动 | MoeKoeMusic | UI 直接读 `privilege`/`copyright.privilege` |

**有没有「门面输出统一模型 + 私有字段放 sidecar」的先例？有，就是 lx**（§2.5）。而且它是唯一一个**证明了 sidecar 可持续**的：队列持久化只存统一模型，重启后靠 `meta` 里的私有 id 仍然能取流。

**推荐做法**

1. **上，但不许再往 `source.Track` 上加网易云字段——它已经有位置了。** 我们 `internal/source/model.go` 已经具备答案：
   - `Availability`（:13-22，注释原文「它不暴露网易云的 fee、privilege、st 等字段」）= lx 的 `_qualitys` + YPM 的 `unavailable` 的合并体，比两家都细；
   - `Track.Kind` + `EpisodeRef`（:65, :80）= YPM 的 `showId` 的正规版；
   - `Private` 式的扩展位现在没有 —— **需要时再加，且只允许 `map[string]string` 或 `json.RawMessage`，由写它的适配器自己读**（lx 的 `meta` 就是这个契约）。
2. **脱钩顺序按「引用密度 × 是否跨层」排，不按符号重要性排。** 先做 `ProgramID`（75 处、全在 app、语义单一：`!= 0` 就是「这是节目」，见 `internal/app/ui_like.go:43,148,170,243-265`），映射成 `Kind == TrackPodcastEpisode` + `EpisodeRef`；`Privilege` 反而先别动——它 46/68 已经在适配器里，剩下 22 处跟着评论/解锁一起迁。
3. **设一道单向门**：从现在起新代码不许出现 `netease.Track`（`catalog*` 别名除外）；老代码靠别名续命。YPM 是重写才干净的，lx 是 sidecar 一步到位的，我们做中间态——**别名 → sidecar → 删别名**，每一步都能编译能跑。
4. **源私有的「动作」不做成字段，做成能力位 + 方法**（YPM `trackMenu`/`menuAction`）。判断标准：如果一个字段只是用来「决定菜单里显示哪几项」，它就不该上模型。

**理由**：`Privilege` 已经证明「适配器内消化私有字段」是可行的（46/68 在适配器里，没有泄漏成架构问题）。剩下要做的不是设计新模型，而是**把 `ProgramID` 这一处泄漏按同样的办法关回去**。lx 证明这条路能走到最后。

**反面例子**
- **SPlayer**：`SongType.free: 0|1|4|8` 是网易云 privilege 的直译，Subsonic 只能 `free: 0` 伪造（`subsonic.ts:239-268`）。**统一模型一旦被第一个源定型，后面每个源都在填别人的字段。**
- **MoeKoeMusic**：`PlaylistDetail.vue:195` `item.privilege == 10` 判 VIP。UI 吃源私有字段的最小代价版本，也是我们 `catalogTrack = netease.Track` 的镜像。

### 3.2 「仅取流源」在别人那里叫什么、怎么建模？

**先纠正一个预期：没有人给它起名字，也没有人给它单独的接口。**

| 项目 | 酷我/QQ 这类「只有播放地址」的服务 | 建模 |
|---|---|---|
| Listen1 | `kuwo`/`qq`/`migu` **是完整 provider**（有 `search`、`bootstrap_track`、`show_playlist`） | 和目录源同一个表，同一套方法；只是被 `auto_choose_source_list` 当取流器用 |
| lx-music | 同理，`searchMusic` 全源可搜，换源时才用 `getMusicUrl` | 同一接口；换源用 `retryedSource` 集合控制 |
| SPlayer | QQ 只有「模糊匹配歌词」一个能力 | **独立小模块 `api/qqmusic.ts`（66 行），不进音源体系** |
| YesPlayMusic | 没有补源概念：每首歌只从它自己的源播 | 不做 |
| YPM 插件 | 一个插件只导出 `search`+`stream` 就是合法的源 | **`ops` 子集天然支持，不需要特判** |

**推荐做法**

1. **保持两个接口，别合并成「同一接口 + 空实现」。** 我们已经有正确的切分：`MusicSource`（目录，进 Registry、进切换列表）vs `StreamResolver`（只取流，`internal/source/source.go`）。补源只实现后者，**用一个独立的 `map[SourceID]StreamResolver` 持有，不进 `Registry.List()`**。现在 `SourceKuwo`/`SourceYouTube` 的注释（`source.go:24-28`「不会注册为 MusicSource，也不出现在可切换音源列表里」）就是这个决策，继续保持。
   - **理由**：Go 的接口是结构化的。`MusicSource` 23 个方法，如果不拆，酷我适配器要写 22 个 `return nil, CodeUnsupported` —— YPM 的 `_no(op)` 之所以好看，是因为 Dart 有默认实现，Go 没有。Listen1/lx 能做「同一接口」是因为它们的「接口」是**约定**（同名静态方法 / 字符串索引），根本不是编译期契约。**别照抄一个 JavaScript 的接口设计到 Go。**
2. **补源匹配必须独立成一层，且必须有「已试集合」。** 放在 `StreamResolver` 链里，不要塞进任何音源。必须抄 lx 的四条：
   - **时长容差 ±5s**（`findMusic`），不是字符串全等；
   - **版本字符一致性**（`versionChars`，防原版↔伴奏/live/remix 串源）——这条最贵但最能减少「换源后变成另一个版本」的投诉；
   - **多歌手排序后比较**（`、&;；/,，|` 拆开 → 排序 → 拼回）；
   - **`retryedSource` 已试集合**（`getOnlineOtherSourceMusicUrl`），否则 A→B→A 死循环。
3. **限流不换源。** lx 的 `err.message == requestMsg.tooManyRequests` 直接 rethrow（`core/music/utils.ts:317`）——换源只会让你更快被全部限流。我们的 `ErrorCode` 已经有 `CodeRateLimited`，直接用。
4. **补源失败要能让上层的「播不了」有语义**：`Availability` + `SourceError.Code` 已经够，不需要新增类型。

**反面例子**
- **Listen1 的弱匹配**：`searchTrack.title === track.title && searchTrack.artist === track.artist`（`js/loweb.js:355-370`），代码里自己两个 TODO。只比全等 → 合唱/版本/标点差异全部失败，用户的体感是「这首就是播不了」。
- **Listen1 缺已试集合**：只用 `filter(i => i !== trackPlatform)` 排除当前平台。两个补源互相指（kuwo 失败 → 去 qq，qq 的 url 其实是 kuwo 的转链）时没有兜底。
- **SPlayer 的「物理隔离 + 平级目录」**：`api/qqmusic.ts` 和 `api/song.ts` 平级，靠 `baseURL: "/api/qqmusic"` 区分，能力边界靠「没人误用」维持。

### 3.3 本地/自建源怎么接最省事？尤其 Subsonic/Navidrome

**四种把本地/自建塞进同一套接口的招数**

| 招数 | 谁 | 具体 |
|---|---|---|
| 就是又一个 Source，只声明 7 个 op | YesPlayMusic | `LocalSource.ops = {home, search, library, album, artist, lyrics, stream}`；`stream()` 返回 `file://…`，`quality: 'lossless'`（`local_source.dart:90-99, 428-440`） |
| 伪装成一个歌单 | Listen1 | `localmusic` 用 `lmplaylist_reserve` 这个假歌单承载整个本地库，`show_playlist` 返回空、`lm_get_playlist` 返回真数据 |
| 一种 source + 借用在线源取流 | lx-music | `source == 'local'`，但文件缺失时去找在线版 |
| 语义分化一个 op | YesPlayMusic | `library()`：自建源表示「整个库」，流媒体源用 `liked`+`savedAlbums` |

**Subsonic/Navidrome 的五个具体坑，业界怎么处理**

**(a) 非数字 id**
- Feishin：`id: item.id.toString()` 原样保留 + 对象上加 `_serverId`。**和我们的 `Ref{Source, ID string}` 同构，推荐。**
- Navidrome：核心模型 `ID string`（`model/album.go:19`），压根没有数字 id。
- SPlayer：哈希成 `1002<hash>` 塞进 `id: number` + `originalId` 存原值（`subsonic.ts:120-131, 244`）。**反面例子**：碰撞风险、不可读、为了迁就一个错误的字段类型而引入新 bug 面。

→ 我们 `Ref.ID` 是 `string`（`source.go:33-38` 注释「可以是数字、路径哈希、Subsonic 字符串 ID；上层不得解析它」），**这一条我们已经对了，不用改**。

**(b) 直链取流 + 鉴权**
- `/rest/stream?id=…&maxBitRate=…&format=…`，**凭据在 query 串里**（Feishin 把 `server.credential` 拼进 URL，`subsonic-controller.ts:1977`）。
- 我们的 `StreamInfo` 有 `URL` + `Headers`，够用——适配器自己把凭据拼进 URL 即可。
- **但要注意**：URL 里带凭据 → **不能进日志、不能当缓存 key**。我们 `StreamInfo.Headers` 的注释（`model.go`）已经写了「用于需要鉴权头的直链」，建议补一句「URL 内含凭据时同样不得落盘/打日志」。这是个真实的风险点，不是理论问题。

**(c) 分页**
- Subsonic 家族有两套：`offset`+`size`（`getAlbumList` 系）和 `startIndex`+`count`（jellyfin 系）。
- 我们的 `PageRequest` 已经同时有 `Offset/Limit/Cursor`（`model.go` 注释：「网易云、Subsonic 常用 Offset；本地扫描和部分自建源可用 Cursor」），**覆盖得住**。
- **真正的坑是 `Total`**：Subsonic 很多接口不返回总数。Feishin 在分页函数里自己累加 `totalRecordCount`（`subsonic-controller.ts` getStreamUrl 之前那段：`totalRecordCount = startIndex + numberOfResults; startIndex += numberOfResults; fetchNextPage = numberOfResults === MAX_SUBSONIC_ITEMS`）——用「这页满没满」推 `HasMore`。我们 `PageInfo.Total < 0 表示不知道` + `HasMore bool` 已经留好位置，**Subsonic 适配器应该返回 `Total: -1` + 用满页判断 `HasMore`，别硬编一个假总数。**

**(d) 音质：这一条和我们现有假设冲突，要特别注意**

Subsonic **没有「档位」概念**，只有 `maxBitRate`/`format` 请求参数，**是否转码由服务端决定**（Navidrome `stream.go:19-40` 的 `transcodeDecision.ResolveRequest`；Feishin 走 OpenSubsonic `transcodeDecision` 扩展，失败一律回直连）。

后果：**`GetStreamURL` 不会告诉你「这首歌有没有无损」。** 客户端要显示档位，只能从列表元数据推断——SPlayer 的 `inferQuality`（`subsonic.ts:133-159`）就是标准做法：

```
samplingRate >= 96000 && bitDepth >= 24        → HiRes
suffix ∈ {flac, ape, wav, aiff, alac, dsd…}   → Lossless
bitDepth >= 16                                 → Lossless
bitRate >= 320                                 → High
bitRate >= 192                                 → Medium
否则                                            → Low
```

→ **Subsonic 适配器要在 `Track` 层就把 `Availability.MaxQuality` 填好**，不能等取流。这正好用上我们 `Availability.MaxQuality`（`model.go:21`）——它现在可能没被任何适配器填，Subsonic 是第一个真正的使用者。

**(e) 认证形状不匹配**
Subsonic 是「`u` + `t=md5(password+salt)` + `s=salt`」或 token，**没有登录流程**，只是一组固定参数。它塞不进我们的 `AuthService`（`Status/Begin/Poll/Login/Logout` 状态机）。
- 业界做法：Feishin 把 credential 当一个字符串存在服务器配置里；SPlayer 更直接——`StreamingServerConfig.password` 明文存（`src/types/streaming.ts:15-40`，注释就写着「密码（明文存储）」）。
- **建议（这是我的设计判断，不是调研结论）**：Subsonic 适配器 `Auth()` 返回 `nil`，不声明任何 `CapLogin*` 能力位，凭据走 `SourceConfig.Values`。别为它伪造一个「登录流程」。

**「本地目录」的额外参考**
- YPM 的做法最省事：**就是 Source 的一个实现，7 个 op，`stream` 返回 `file://`**。注意它把 quality 写死 `lossless`，bitRate 不填。
- Listen1 的「伪装成歌单」在 Go 里等价于：把本地库实现成 `BrowseService` + 一个 `CollectionLibrary` 的 `Collection`。我们 `CollectionKind` 已经有 `CollectionLibrary`/`CollectionFolder`（`model.go`），**不需要新概念**。
- lx 的反向用法（本地缺文件 → 找在线源补）说明：**本地源也可以当补源的需求方**，而不是只当被补的一方。我们的 `StreamResolver` 链天然支持这个方向，不用改设计。

---

## 4. 如果只记三条

1. **统一模型的健康度 = 顶层字段里有多少是某一个源的语义。** lx 顶层 6 个字段（`id/name/singer/source/interval/meta`）全是通用概念；SPlayer 的 `free`/`mv`/`alia`/`dj`/`pc` 全是网易云。私有 id 放 sidecar，并由**写它的适配器自己读回来**（lx `toOldMusicInfo`）。
2. **能力位是数据，不是编译期常量。** YPM 从「导出了哪些函数」推断 searchKinds；Feishin 从「服务器版本」推 features；Listen1 是数组里的布尔字段；lx 是 `supportQuality` 表。**没有一家把能力写死在代码分支里。**
3. **换源/补源是独立一层，有匹配策略、有已试集合、有「限流不换源」。** lx 的 `findMusic`（±5s 时长 + 版本字符 + 多歌手排序 + 9 级优先级）是唯一认真做过的实现。

## 5. 出处索引（文件:行，均来自 §0 表中的 commit）

**YesPlayMusic**
- `AGENTS.md`（「no built-in online source」）、`pubspec.yaml`（Dart/Flutter）
- `lib/music/source.dart:44` `Op` / `:92` `Source` / `:97` `ops` / `:103` `searchKinds` / `:114` `_no` / `:263` `Sources`
- `lib/music/models.dart:144` `Track` / `:153` `unavailable` / `:175` `showId` / `:181` `key` / `:742` `AudioStream` / `:961` `TrackMenu`
- `lib/music/source.dart:151` `library()` 的「整个库都是用户的」注释 / `trackMenu` 与 `menuAction` 方法
- `lib/music/local/local_source.dart:79,90,428-440`
- `lib/plugin/plugin_source.dart`
- `docs/plugins.md`（manifest 字段表、`searchKinds` 推断、最小插件示例）

**Listen1**
- `listen1_chrome_extension/js/loweb.js:4-75` `PROVIDERS` / `:81-100` 三个筛选函数 / `:122-155` `allmusic` 交错合并 / `:340-403` 换源 + 两个 TODO
- `listen1_chrome_extension/js/provider/netease.js:249-259` track 形状
- `listen1_chrome_extension/js/provider/localmusic.js` 伪装歌单
- `listen1_desktop/package.json`（壳）+ `.gitmodules`（本体是子模块）

**SPlayer**
- `src/types/main.ts:61-120` `SongType`
- `src/api/streaming/index.ts`（10 行，只有重导出）/ `subsonic.ts:112` `getStreamUrl` / `:120-131` `stringToNumericId` / `:133-159` `inferQuality` / `:239-268` `convertSubsonicSong`
- `src/stores/streaming.ts:156,168,216,271,307,340,369,398,424,446,476,497,524` if-else 分派
- `src/api/qqmusic.ts`（66 行，仅歌词）+ `core/player/LyricManager.ts:1`、`core/resource/DownloadManager.ts:7`
- `src/types/streaming.ts:10-40` `StreamingServerType` / `StreamingServerConfig`（明文密码）

**MoeKoeMusic**
- `src/utils/apiBaseUrl.js`
- `src/views/PlaylistDetail.vue:195,451,478`、`src/views/Home.vue:131`（`privilege` 泄漏）

**lx-music**
- `src/common/types/music.d.ts:11-87`（`MusicInfoMetaBase` / `_online` / `_kg` / `_tx` / `_mg` / `MusicInfoOnline`）
- `src/common/utils/tools.ts:3` `toNewMusicInfo` / `:58` `toOldMusicInfo`
- `src/renderer/utils/musicSdk/index.js:12-60` 注册 / `:63-74` `searchMusic` / `:75-176` `findMusic`
- `src/renderer/utils/musicSdk/api-source.js`、`api-source-info.ts`（音源 × API 维度、`supportQualitys` 表）
- `src/renderer/core/music/index.ts`（三分支）/ `utils.ts:223` `getPlayQuality` / `:237` `getOnlineOtherSourceMusicUrl`（`retryedSource`）/ `:291-334` `handleGetOnlineMusicUrl` / `:317` 限流不换源
- `src/renderer/core/music/local.ts` + `utils.ts:159` `getOnlineOtherSourceMusicUrlByLocal`

**Feishin**
- `src/shared/api/{subsonic,navidrome,jellyfin}/`（types + normalize 分层）
- `src/shared/api/subsonic/subsonic-normalize.ts:228` `id: item.id.toString()`、`gain`/`peak` 映射
- `src/shared/types/domain-types.ts:176,226,284,314,355,394` `_serverId`
- `src/renderer/api/subsonic/subsonic-controller.ts:1973-2060` `getStreamUrl`（三种转码模式 + 全部回退直连）
- `src/shared/api/utils.ts:46` `hasFeature` / `:92` `getFeatures`（版本 → 能力表）

**Navidrome**
- `server/subsonic/stream.go:19-40`、`server/subsonic/transcode.go`（449 行）、`model/album.go:19`

**我们自己的代码**
- `internal/source/source.go:24-28`（酷我/YouTube 不注册）、`:33-38`（`Ref.ID` 不透明）、`StreamResolver`、`ErrorCode`
- `internal/source/model.go:6-22`（`TrackKind` / `Availability`）、`:63-81`（`Track` 的 `Kind`/`Availability`/`PodcastRef`/`EpisodeRef`）、`PageRequest`/`PageInfo`
- `internal/app/catalog.go`（`catalog*` 别名 69 处）、`internal/app/ui_like.go:43,148,170,243-265`（`ProgramID != 0` 当类型判别式）

## 6. 未确认 / 没查到的

- **YesPlayMusic v2（Vue 版）的 `src/provider/` 结构**——仓库已重写为 Flutter，depth-1 克隆没有历史。本文只断言「v3 已无内置音源」，不断言 v2 细节。
- **MoeKoeMusic 是否曾经支持过多源**——只看了当前 commit，`grep` 无其他源痕迹，历史未查。
- **lx 的 `versionChars` 具体字符表**——`src/renderer/utils/musicSdk/versionChars.ts` 存在且被 `findMusic` 使用，但没逐条读完。
- **Feishin 分页兜底的确切行号**——逻辑确认（累加 `totalRecordCount`、用满页判断 `HasMore`），精确行号未锁定（在 `subsonic-controller.ts` 的 `getStreamUrl` 之前那个分页函数里）。
- **SPlayer / YesPlayMusic 是否做跨源换源**——在两仓库里 `grep toggleSource|otherSource|switchSource|换源` 均零命中（SPlayer 只 `fallback` 匹配到无关的封面配色兜底）。所以判定「不做换源」；但它们是否**曾经**做过、后来删掉，未查历史。
- **Navidrome 的版本号**——`consts/consts.go` 里没找到 `Version` 常量（可能在 `git/` 或构建期注入），只锁定了 commit `a7269e6`。
