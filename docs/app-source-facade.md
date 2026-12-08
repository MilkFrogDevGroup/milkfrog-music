# app 目录门面（v1）

`internal/app/catalog.go` 里的 `Catalog` 是页面读取目录数据的唯一入口。
v1 不再写死网易云：每次调用都从 `source.DefaultRegistry()` 读取当前激活
音源，再决定走哪个实现。

## 分派

- 当前激活音源是 `netease` 时，门面调用 `neteaseCatalog`。它仍是 v0
  那套 `internal/netease` 函数，请求、返回和错误保持字节级不变。它是
  过渡期的兼容实现，唯一调用方是 `registryCatalog` 的 NetEase 分支；
  等页面和播放器迁到统一模型后删除。
- 当前激活音源是其它音源时，门面用 `Registry.Active(ctx)` 取得
  `MusicSource`，把 12 个方法转到该接口，并把统一模型转换成 app 仍在使用
  的兼容模型（`catalogTrack` 等，底层暂时仍是 `netease.*`）。
- 注册中心加载非当前音源失败时，门面返回该错误，页面沿用现有的“加载
  失败/重试”状态；不会假装查询成功。

`catalogRef(id)` 也从注册中心读当前音源，因此切换激活源后，页面新生成的
`source.Ref` 会跟着换源。页面里的 `route.id` 暂时仍是 `int64`，这是
`docs/source-engine.md` 第 3 步允许的兼容做法；兼容模型也仍然要求十进制
字符串 id。支持非数字 id 要等页面和模型迁移。

## 身份约定

- 所有跨页面的对象身份统一用 `source.Ref`：`Source` 是音源，`ID` 是
  音源自己的字符串 id。NetEase 兼容实现把 `ID` 按十进制解析成 `int64`
  后交给旧函数。
- 对象种类由门面的方法名表达（`Playlist`/`Album`/`Artist`），`Ref`
  本身不带种类。若以后同一音源的歌单和专辑可能共用 id，需要另加
  `Kind`。
- 歌手动态按账号 id 请求，所以 `ArtistEvents` 收的是该账号的 `Ref`，
  不是歌手页的 `Ref`。

## 错误与空结果（v1 契约）

这两类结果刻意不同：

1. **能力不支持：空结果 + `err == nil` + 日志。** 当前音源没有声明某个
   目录能力（例如 `CapCharts`），或声明了但返回 `CodeUnsupported` 时，
   门面返回该方法的零值，不新增 UI、不显示新的空状态。日志会明确写
   `source "..." does not support charts`，和“查询成功但没有结果”区分开。
   这样页面沿用 v0 已有的空状态，不会因为缺能力而报错或崩溃。
2. **Ref 不合法：可识别的 `*source.SourceError`。** `Ref.Source` 不是
   当前音源时返回 `CodeUnsupported`；`Ref.ID` 不能按十进制解析时返回
   `CodeConfig`。这不是“源没有这项能力”，而是调用方把对象身份弄错了；
   静默返回空会掩盖 bug。现有页面已经有加载失败/重试分支，所以返回错误
   不需要新 UI。

NetEase 的有效 ref 仍保持 v0 的请求和错误。只有以前会被静默吞掉的
“跨源 ref / 非法 id”改成上面的可识别错误。

## 激活源切换

激活源只有注册中心一个读写点：`Registry.ActiveID()` / `Registry.SetActive`。
`source.ActiveSourceConfig` 的 `save` 钩子可以以后接设置持久化；v1 不做
设置页。切换后：

- 门面下次调用读到新源；
- `catalogRef` 生成新源的 ref；
- 播放器的取流路径已直接读 `source.DefaultRegistry().Active(ctx)`，因此
  也跟随新源。

## 已知的引擎接口缺口

`MusicSource` 目前没有下面两个方法，v1 只能做保守处理：

- **搜索建议**：没有 `SearchSuggest`。门面在音源声明
  `CapSearchSuggest` 时退回一次 `Search(SearchAll, limit=10)` 并映射成
  建议；没有声明能力则空结果 + 日志。建议给 `MusicSource` 增加
  `SearchSuggest(ctx, query string, limit int) (SearchResult, error)` 或
  独立 `SuggestService`。
- **歌手动态分页**：没有 `GetArtistEvents`，只有 `ArtistDetail.Events`，
  无法表达 `before`/`more` 分页。门面在非 NetEase 源上返回空结果 + 日志。
  建议增加 `GetArtistEvents(ctx, ArtistEventsRequest) (EventPage, error)`，
  请求带账号 `Ref`、`Limit` 和 `Before`。

这两项不阻塞 NetEase 的 v0 行为，因为 NetEase 仍走兼容实现。

## 模型边界

门面返回的仍是 app 内的兼容类型别名（`catalogTrack`、`catalogPlaylist`
等），底层暂时就是 `netease.Track`、`netease.Playlist`。原因是播放器、
队列、喜欢、评论和未迁移的页面还共用这些模型，其中包含 `Privilege`、
`ProgramID`、`Creator.UserID`、`SpecialType` 等统一模型故意没有的字段。
直接换成 `source.Track` 会改变播放权限、播客和歌单编辑行为。

所以 v1 只完成：读操作收口到门面；输入身份收口到 `source.Ref`；激活源
从注册中心来。门面输出的统一模型迁移要等播放器和剩余页面一起做。

## app 层依赖的网易云语义（D2 契约）

兼容模型仍是 `netease.Track` 等别名，但 app 业务代码只允许依赖下面这些
语义，不许直接读网易云私有字段：

- **播客单集判别**：用 `trackKindOf` / `isEpisode`。它们把 `ProgramID != 0`
  解释成 `source.TrackPodcastEpisode`；页面不要再写 `tr.ProgramID != 0`
  这种隐式类型判别。
- **单集身份**：喜欢、字幕和播客页仍按网易云 program id 记账，用
  `programIDOf`；播客 id 用 `podcastIDOf`。这些 helper 集中在
  `internal/app/track_semantics.go`，是 app 生产代码里读取 `ProgramID` /
  `PodcastID` 的唯一位置。
- **可播放性**：用 `netease.Track.Playable()` / `Unlockable()`（经
  `app.canPlay`），不要读 `Privilege.St` / `Privilege.Pl`。`Privilege` 和
  `Fee` 只允许出现在 `catalog_registry.go` 的
  `catalogPrivilegeFromSource` 里，那里把统一模型的 `source.Availability`
  写成兼容形状；这是门面边界，不是业务判断。
- **写兼容字段**：只有门面转换（`catalogTrackFromSource` 等）可以把
  `source.Track.EpisodeRef` / `source.Availability` 写成 `ProgramID` /
  `PodcastID` / `Privilege` / `Fee`。页面和播放器不写这些字段。
- **新代码**：不得新增对 `netease.Track` 私有字段的读取；需要新语义时先看
  `source.Track` / `Availability` 是否已表达，表达不了就加 app helper 并在
  报告里记 API 缺口，不要扩大泄漏。

实测（2026-12-08，`rg -n ProgramID internal/app --glob '*.go'`）：生产代码
从 32 行降到 4 行（helper 内 2 处读取、门面 1 处写入、1 行说明），其余 12 行
在测试里。`Privilege` 生产代码 4 行全在 `catalog_registry.go` 的兼容转换里。

## 已完成

- 首页/每日推荐/榜单、搜索与建议、专辑、歌手、歌单的读操作经门面。
- 门面按注册中心的激活源分派；NetEase 保留 v0 兼容实现。
- 非 NetEase 源按能力位降级：空结果 + 日志，不报错。
- 激活源切换后，门面的 ref 和播放器取流都跟随新源（有 fake source 测试）。

## 没换的部分

登录与账号、喜欢与“我的音乐”、歌单编辑、播客/FM、评论/MV 仍直接调用
网易云。它们依赖可选服务接口、账号态或写操作，不属于本批纯读目录迁移。
`ui_radio.go` 里的歌单详情、`ui_library.go` 的本地匹配也保持原样。
播放器的 `netease.Stream`、账号的 `netease.Profile` 和关注歌手的写操作
仍是兼容模型；等统一模型迁移时一起处理。
