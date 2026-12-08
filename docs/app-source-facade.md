# app 目录门面（v0）

`internal/app/catalog.go` 里的 `Catalog` 是页面读取目录数据的唯一入口。
它不接注册中心，也不改变网易云行为；v0 的 `neteaseCatalog` 只把每个调用
转发现有 `internal/netease` 函数。

## 身份约定

- 所有跨页面的对象身份统一用 `source.Ref`：`Source` 是音源，
  `ID` 是音源自己的字符串 id。网易云实现把 `ID` 按十进制解析成 `int64`
  后交给旧函数。
- 页面里的 `route.id` 暂时仍是 `int64`，这是 `docs/source-engine.md`
  第 3 步允许的兼容做法。页面调用门面时用 `catalogRef(id)` 生成 `Ref`，
  不再把裸数字直接传给网易云函数。
- 对象种类由门面的方法名表达（`Playlist`/`Album`/`Artist`），`Ref`
  本身不带种类。若以后同一音源的歌单和专辑可能共用 id，需要另加
  `Kind`，目前先按现有设计落地。
- 歌手动态按网易云账号 id 请求，所以 `ArtistEvents` 收的是该账号的
  `Ref`，不是歌手页的 `Ref`。

## 方法

`Catalog` 有 12 个方法：

- 搜索：`Search`、`SearchSuggest`
- 首页：`FeaturedPlaylists`、`Charts`、`DailySongs`、`RecommendedPlaylists`
- 详情：`Playlist`、`Album`、`Artist`
- 歌手作品：`ArtistLatestSongs`、`ArtistAlbums`、`ArtistEvents`

输入里的 `source.SearchKind` 在门面内映射成网易云的搜索类型；其它对象
用 `source.Ref`。

## v0 的模型边界

页面现在不再直接 import 网易云来读目录，但门面返回的仍是 app 内的兼容
类型别名（`catalogTrack`、`catalogPlaylist` 等），底层暂时就是
`netease.Track`、`netease.Playlist`。原因是播放器、队列、喜欢、评论和
未迁移的页面还共用这些模型，其中包含 `Privilege`、`ProgramID`、
`Creator.UserID`、`SpecialType` 等统一模型故意没有的字段。直接换成
`source.Track` 会改变播放权限、播客和歌单编辑行为。

因此 v0 只完成两件事：把读操作收口到门面；把输入身份收口到
`source.Ref`。门面输出的统一模型迁移要等播放器和剩余页面一起做。

## 不支持的能力

门面收到非当前音源（目前只支持 `netease`）的 `Ref`，或无法解析的 id 时，
返回零值并写一条日志，不新增 UI、不显示新的空状态。这符合本阶段的保守
降级要求；等某个音源真正接入时，再按能力位决定页面是否显示入口。

## 已完成

- 第一批：首页/每日推荐/榜单（`ui_main.go`、`ui_pages.go`、`ui_daily.go`、
  `ui_scene.go`）、搜索与建议（`ui_search.go`、`ui_suggest.go`、
  `ui_phone_search.go`）、专辑（`ui_album.go`）、歌手（`ui_artist.go`）、
  歌单（`ui_pages.go`）不再直接调用网易云读函数。
- 第二批：队列、多选和播放视图读取的条目改用门面的兼容类型
  （`catalogTrack`），没有改播放器或取流。
- 封面尺寸通过 `artworkSize` 收口，页面不再直接调用 `netease.Sized`。

## 没换的部分

登录与账号、喜欢与“我的音乐”、歌单编辑、播客/FM、评论/MV 仍直接调用
网易云。它们依赖可选服务接口、账号态或写操作，不属于本批纯读目录迁移。
`ui_radio.go` 里的歌单详情、`ui_library.go` 的本地匹配也保持原样。
播放器的 `netease.Stream`、账号的 `netease.Profile` 和关注歌手的写操作
仍是兼容模型；等统一模型迁移时一起处理。
