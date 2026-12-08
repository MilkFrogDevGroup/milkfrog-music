# 网易云音源适配器实现说明

本文件记录 `internal/source/netease` 的实际实现，不改变
`docs/source-engine.md` 的结论。

## 范围

这是一个只读适配器：搜索、目录、取流、歌词和推荐。它实现
`source.MusicSource` 和 `source.StreamResolver`。`Factory` 由
`internal/source/builtin` 在 app 启动时注册进注册中心；播放器使用
当前激活源取流，未注册时退回这一适配器实例。

| 文件 | 作用 |
| --- | --- |
| `source.go` | `Source`、能力位、`MusicSource` 方法 |
| `client.go` | 带 `context` 的公开 Web API 请求层 |
| `map.go` | 网易云原始结构到统一模型的纯函数 |
| `suggest.go` | 搜索建议，复用登录会话 |
| `events.go` | 歌手账号动态的分页读取 |
| `quality.go` | 音质枚举、码率语义与降级链 |
| `lyrics.go` | LRC / YRC 解析和翻译合并 |
| `errors.go` | 网易云/HTTP/网络错误到 `SourceError` 的映射 |
| `factory.go` | 惰性工厂：只登记能力位，`Open` 时才创建实例 |

## 能力位

声明：

- 搜索歌曲、专辑、歌手、歌单、用户、播客，以及搜索建议。
- 歌曲详情、取流、歌词、逐字歌词、歌词翻译。
- 专辑、歌手、歌手热门/最新作品、歌手专辑、歌手动态、歌单、排行榜。
- 首页推荐、每日推荐。
- 播放上报（`CapPlaybackReport`，需要登录会话）。

不声明，且对应子服务返回 `nil`：

- 登录、喜欢/歌单编辑、私人 FM/心动模式、评论、播客详情、MV、目录浏览
  （不实现独立的 `BrowseService`）。

目录请求会复用 `internal/netease` 已恢复的登录会话，但适配器仍不实现
`AuthService`：扫码/账号界面保留在 app 与旧包，适配器只读会话，因此不
声明 `CapLogin*`。

`Auth()`、`Library()`、`Podcasts()`、`Comments()`、`Radio()`、
`Videos()` 都返回 `nil`；`Reporter()` 返回适配器自身。目录浏览不挂在
`MusicSource` 上，适配器也不实现 `BrowseService`。调用方应先看能力位。

## 会话边界

- 目录请求由本包自己的 `apiClient` 发出，全部使用
  `http.NewRequestWithContext`，因此搜索、翻页、推荐和页面离开都能取消。
- 取流和歌词委托给 `internal/netease` 已有的
  `SongURLOnceContext` / `LyricsContext`，它们已经支持取消；取流会复用
  该包已经恢复的 `MUSIC_U` 会话。
- 本包不实现 `AuthService`，也不保存或清除 cookie。它只通过
  `internal/netease.SessionCookieHeader()` 读取一份只读快照，并把它作为
  `Cookie` 头发给目录请求；因此登录后的搜索、每日推荐和“我的”目录与
  取流、歌词使用同一个账号。登录流程本身仍留在 app 和旧包。

## 播放上报

- `ReportPlayback` 走 `internal/netease.ReportPlayContext`，由旧包使用
  已有 WEAPI 加密向 `/weapi/feedback/weblog` 发送一条 `action=play` 日志。
- `Played` 按整秒写入，`Completed` 为真时带 `end=playend`。
- 没有会话时直接返回 `CodeUnauthorized`；网易云返回 301、403、-460
  时分别映射为 `CodeUnauthorized`、`CodeForbidden`、`CodeRateLimited`，
  不静默吞掉。
- 播放器目前没有调用它：现有流程没有播放上报触发点。接口和适配器先
  落地，等确定“何时算一次播放”后再接入。

## 音质协商

统一档位到网易云 level 的映射是唯一的：

| 统一 `Quality` | 网易云 level |
| --- | --- |
| `QualityLow` | `standard` |
| `QualityMedium` | `higher` |
| `QualityHigh` | `exhigh` |
| `QualityLossless` | `lossless` |
| `QualityHiRes` | `hires` |

降级链由适配器决定，播放器只读结果：

1. `AllowQualityFallback=false`：只请求目标档位。网易云返回更低档位时，
   适配器不接受，返回 `CodeUnavailable`。
2. `AllowQualityFallback=true`：按目标档位向下逐档请求，直到
   `QualityLow`。
3. 只有网易云明确返回 `ErrUnavailable`（无版权、预览、无 URL）时，才继续
   下一档。超时、限流和网络错误不会悄悄降档，而是返回可重试错误，由调用方
   决定是否重试。
4. 返回的 `StreamInfo.Quality` 一律取响应里的实际 `level`，不取请求值。
   `Format` 取实际 `type`。`Bitrate` 只对 128/192/320 kbps 三档填名义值；
   无损和 Hi-Res 网易云不返回码率，留 0，避免伪造。
5. `Gain`/`Peak` 原样放进 `StreamInfo`，播放器归一化不再依赖私有
   sidecar。签名 URL 查询串带 `expires` 时解析为 `ExpiresAt`；网易云
   通常不返回过期时间，此时保持零值表示未知。

## 错误映射

| 上游 | 统一 `Code` | 可重试 |
| --- | --- | --- |
| `context.Canceled` | `CodeCanceled` | 否 |
| `context.DeadlineExceeded` | `CodeTemporary` | 是 |
| `netease.ErrUnavailable` | `CodeUnavailable` | 否 |
| 网易云 `-460`、HTTP 429 | `CodeRateLimited` | 是 |
| 网易云 301 / HTTP 401 | `CodeUnauthorized` | 否 |
| 网易云 403 / HTTP 403 | `CodeForbidden` | 否 |
| 网易云 404 / HTTP 404 | `CodeNotFound` | 否 |
| HTTP 5xx、连接错误 | `CodeTemporary` | 是 |
| JSON/解码失败 | `CodeDecode` | 否 |
| 其他未知错误 | `CodeInternal` | 否 |

原始错误保留在 `SourceError.Err` 中，`errors.Is/As` 仍可工作。

## 测试

`testdata/` 使用网易云响应结构的 JSON fixture，不打真实网络：

- 常规歌曲、字段缺失、空数组、多歌手和播放权限。
- 歌单与 `trackIds` 分页。
- 无版权/无 URL 的取流结果。
- LRC 旧格式、YRC 新格式、翻译合并。
- 音质降级、禁止降级、取消请求。
- 错误映射表。

## 需要拍板的问题

1. **登录后的目录会话**：本包的目录请求和 `internal/netease` 的 cookie
   jar 是隔离的。要实现“登录后的搜索/每日推荐/我的音乐”，需要决定是让
   `internal/netease` 暴露会话给适配器，还是由适配器实现完整的
   `AuthService`。本阶段没有擅自改旧包。
2. **`CapSearchSuggest` 没有对应方法**：`MusicSource` 有该能力位，但没有
   `SearchSuggest` 接口；因此本适配器不声明它。
3. **`CapArtistEvents` 没有独立方法**：只能通过
   `ArtistDetail.Events` 返回。本适配器不声明该能力，`Events` 留空。
4. **`MaxPageSize` 是全局字段**：网易云搜索和歌单的实际上限不同，本适配器
   填 1000，由调用方传有限 `Limit`。
5. **无版权与地区限制没有分开的 Code**：两者目前都落到
   `CodeUnavailable`。如果 UI 需要区分“换源”与“该地区不可用”，需要新增
   统一错误种类。
6. **超长歌单**：`/api/v6/playlist/detail` 的 `trackIds` 是分页依据；如果
   上游只返回前 1000 个 ID，本适配器无法翻到更后面。需要时可增加
   playlist/track/all 接口。
7. **`SearchAll`**：使用网易云综合搜索 type 1018。若上游行为变化，可退回
   为多个类型请求的合并。
