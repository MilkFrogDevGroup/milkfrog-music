// Package source 定义可插拔音源引擎的稳定契约。
//
// 这一层只描述“音源能做什么”和“应用需要什么”，不包含任何网易云字段、
// HTTP 细节或具体音源实现。网易云、QQ 音乐、本地目录、Subsonic 等
// 都通过适配器实现这里的接口；界面与播放器只依赖这里。
package source

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// SourceID 是音源的稳定标识。它不随显示名变化。
type SourceID string

const (
	// SourceNetEase 是当前内置的网易云音源。
	SourceNetEase SourceID = "netease"
	// SourceQQMusic identifies native QQ Music MIDs.
	SourceQQMusic SourceID = "qqmusic"
	// SourceLocal 是本地目录或本地音乐库。
	SourceLocal SourceID = "local"
	// SourceSubsonic 是 Subsonic 兼容的自建 HTTP 音源。
	SourceSubsonic SourceID = "subsonic"
	// SourceKuwo 是仅取流补源：它没有目录、搜索或登录，不会注册为
	// MusicSource，也不出现在可切换音源列表里。
	SourceKuwo SourceID = "kuwo"
	// SourceYouTube 是仅取流补源，边界与 SourceKuwo 相同。
	SourceYouTube  SourceID = "youtube"
	SourceBilibili SourceID = "bilibili"
)

// Ref 是跨音源引用一个对象所需的最小身份。
//
// ID 由音源自己解释，可以是数字、路径哈希、Subsonic 字符串 ID；
// 上层不得解析它，也不得跨音源比较。
type Ref struct {
	Source SourceID `json:"source"`
	ID     string   `json:"id"`
}

// Quality 是应用使用的统一音质档位。
//
// 它是“意图”而不是固定码率：不同音源对同一档位的实现可以不同，
// 最终必须以 StreamInfo.Quality 和 Bitrate 为准。
type Quality uint8

const (
	QualityUnknown  Quality = iota
	QualityLow              // 约 128 kbps，对应网易云 standard
	QualityMedium           // 约 192 kbps，对应网易云 higher
	QualityHigh             // 约 320 kbps，对应网易云 exhigh
	QualityLossless         // CD 级无损，通常是 FLAC
	QualityHiRes            // 高于 CD 的无损，对应网易云 hires
)

// AudioFormat 是流或文件的音频容器格式。
type AudioFormat string

const (
	FormatMP3  AudioFormat = "mp3"
	FormatAAC  AudioFormat = "aac"
	FormatM4A  AudioFormat = "m4a"
	FormatFLAC AudioFormat = "flac"
	FormatWAV  AudioFormat = "wav"
	FormatOGG  AudioFormat = "ogg"
	FormatOpus AudioFormat = "opus"
)

// StreamDelivery 说明流的交付方式。
type StreamDelivery string

const (
	DeliveryURL       StreamDelivery = "url"        // 可直接 GET 的 HTTP(S) 地址
	DeliveryLocalFile StreamDelivery = "local_file" // 本机文件路径
	DeliveryProxy     StreamDelivery = "proxy"      // 由音源提供的本地代理或中转地址
)

// CapabilitySet 是音源能力位。零值表示什么都不能做。
type CapabilitySet uint64

const (
	CapSearchTracks CapabilitySet = 1 << iota
	CapSearchAlbums
	CapSearchArtists
	CapSearchPlaylists
	CapSearchUsers
	CapSearchPodcasts
	CapSearchSuggest

	CapTrackDetail
	CapStreamURL
	CapLyrics
	CapWordLyrics
	CapLyricsTranslation

	CapAlbum
	CapArtist
	CapArtistTracks
	CapArtistAlbums
	CapArtistEvents
	CapPlaylist
	CapPlaylistEdit
	CapCharts
	CapRecommend
	CapDailyRecommend

	CapRadio
	CapPodcast
	CapComments
	CapLikeTrack
	CapLikeComment
	CapFollowArtist
	CapFollowPodcast
	CapMV

	CapLoginQRCode
	CapLoginPhone
	CapLoginPassword
	CapLoginToken

	CapPlaybackReport
	CapBrowse
	CapLocalFiles
)

// AuthMethod 是音源支持的登录方式。
type AuthMethod string

const (
	AuthQRCode   AuthMethod = "qrcode"
	AuthPhone    AuthMethod = "phone"
	AuthPassword AuthMethod = "password"
	AuthToken    AuthMethod = "token"
)

// AuthState 是登录流程的通用状态。
type AuthState string

const (
	AuthSignedOut AuthState = "signed_out"
	AuthPending   AuthState = "pending"
	AuthScanned   AuthState = "scanned"
	AuthConfirmed AuthState = "confirmed"
	AuthExpired   AuthState = "expired"
	AuthFailed    AuthState = "failed"
)

// Capabilities 声明一个音源在运行时真正能提供的功能。
//
// Features 是能力位；Qualities 是能协商的音质档位，空切片表示音源
// 不参与音质协商；AuthMethods 与登录能力位对应；MaxPageSize 为 0
// 时由音源自行决定，调用方仍应传入有限 Limit。
type Capabilities struct {
	Features    CapabilitySet
	Qualities   []Quality
	AuthMethods []AuthMethod
	MaxPageSize int
}

// SourceInfo 是注册中心对外展示的音源信息。
type SourceInfo struct {
	Isolated     bool // Exclude this instance from external metadata matching.
	ID           SourceID
	DisplayName  string
	Capabilities Capabilities
	BuiltIn      bool
}

// SourceConfig 是打开音源时传入的配置。
//
// 敏感信息不应长期以明文字段保存；具体实现应把令牌交给系统凭据存储。
// 这里的 Values 只用于非敏感配置和本次打开所需的短生命周期参数。
type SourceConfig struct {
	Values map[string]string
}

// SourceFactory 负责按需创建一个音源实例。注册中心只保存工厂，
// 第一次真正访问某个音源时才 Open。
type SourceFactory interface {
	Info() SourceInfo
	Open(ctx context.Context, cfg SourceConfig) (MusicSource, error)
}

// SourceState 是注册中心观测到的音源生命周期状态。
type SourceState string

const (
	SourceUnloaded SourceState = "unloaded"
	SourceLoading  SourceState = "loading"
	SourceReady    SourceState = "ready"
	SourceFailed   SourceState = "failed"
)

// SourceStatus 是注册中心对一个音源的当前视图。
type SourceStatus struct {
	Info       SourceInfo
	State      SourceState
	LastErr    string
	LastUsedAt time.Time
}

// Registry 是音源注册中心。
//
// Register 只登记工厂；Lookup 负责懒加载并返回同一个音源实例。
// 单个音源加载失败不得影响其他音源，调用方应读取 SourceStatus
// 展示失败状态。实现必须并发安全。
type Registry interface {
	Register(factory SourceFactory) error
	Lookup(ctx context.Context, id SourceID) (MusicSource, error)
	List() []SourceInfo
	// OrderedSources returns every registered source in the listener's order.
	OrderedSources() []SourceInfo
	// EnabledSources returns the enabled sources in the listener's order.
	EnabledSources() []SourceInfo
	Statuses() []SourceStatus
	ActiveID() SourceID
	Active(ctx context.Context) (MusicSource, error)
	SetActive(ctx context.Context, id SourceID) error
	// SetSourceEnabled turns a registered source on or off. The last enabled
	// source cannot be turned off, and disabling the active source activates
	// the first enabled source in order.
	SetSourceEnabled(ctx context.Context, id SourceID, enabled bool) error
	// MoveSource moves a source to another place in the listener's order.
	MoveSource(ctx context.Context, from, to int) error
	Close(ctx context.Context) error
}

// MusicSource 是音源引擎的核心接口。
//
// 所有方法都必须尊重 ctx：切歌、关闭页面或用户取消时立即返回。
// 不支持某个可选服务时，Auth、Library、Podcasts、Comments、Radio、
// Videos、Reporter 可以返回 nil；调用方必须先检查能力位。
// 目录浏览不在核心接口里，调用方把源断言成 BrowseService 再使用。
// 未实现的方法也可以返回 CodeUnsupported 的 SourceError，便于直接
// 由泛化调用路径使用。
type MusicSource interface {
	ID() SourceID
	DisplayName() string
	Capabilities() Capabilities

	Search(ctx context.Context, req SearchRequest) (SearchResult, error)
	SearchSuggest(ctx context.Context, query string) (SearchSuggestions, error)
	GetTrack(ctx context.Context, ref Ref) (*Track, error)
	GetTracks(ctx context.Context, refs []Ref) ([]Track, error)
	GetStreamURL(ctx context.Context, req StreamRequest) (*StreamInfo, error)
	GetLyric(ctx context.Context, ref Ref) (*Lyric, error)

	GetAlbum(ctx context.Context, ref Ref, page PageRequest) (*AlbumDetail, error)
	GetArtist(ctx context.Context, ref Ref) (*ArtistDetail, error)
	GetArtistTracks(ctx context.Context, req ArtistTracksRequest) (TrackPage, error)
	GetArtistAlbums(ctx context.Context, req ArtistAlbumsRequest) (AlbumPage, error)
	GetArtistEvents(ctx context.Context, req ArtistEventsRequest) (EventPage, error)
	GetPlaylist(ctx context.Context, ref Ref, page PageRequest) (*PlaylistDetail, error)
	GetCharts(ctx context.Context) ([]Chart, error)
	GetRecommend(ctx context.Context, req RecommendRequest) (*Recommendation, error)

	Auth() AuthService
	Library() LibraryService
	Podcasts() PodcastService
	Comments() CommentService
	Radio() RadioService
	Videos() MVService
	Reporter() PlaybackReporter
}

// StreamResolver 是播放器真正依赖的最小取流接口。
//
// 它允许播放器只依赖“按 Ref 和音质取流”，不依赖具体音源包，也不
// 依赖完整目录能力。跨源补源可以用实现了该接口的链式解析器完成。
type StreamResolver interface {
	GetStreamURL(ctx context.Context, req StreamRequest) (*StreamInfo, error)
}

// DownloadResolver returns only a file the provider independently authorized for saving.
type DownloadResolver interface {
	GetDownloadURL(context.Context, StreamRequest) (*StreamInfo, error)
}

// AuthService 是音源自己的登录态服务。扫码、手机号、密码或令牌登录
// 都走同一套状态机；没有登录能力的音源返回 nil。
type AuthService interface {
	Status(ctx context.Context) (AuthStatus, error)
	Begin(ctx context.Context, method AuthMethod) (LoginChallenge, error)
	Poll(ctx context.Context, challengeID string) (LoginPoll, error)
	Login(ctx context.Context, credential Credential) (AuthStatus, error)
	Logout(ctx context.Context) error
}

// LibraryService 是“我的音乐”相关写操作。它把喜欢、歌单编辑、关注
// 歌手和订阅播客集中在一起，避免把这些网易云专有动作塞进目录接口。
type LibraryService interface {
	LikedTracks(ctx context.Context, page PageRequest) (TrackPage, error)
	SetTrackLiked(ctx context.Context, ref Ref, liked bool) error
	LikedTrackRefs(ctx context.Context) ([]Ref, error)

	Playlists(ctx context.Context) (made, saved []Playlist, err error)
	CreatePlaylist(ctx context.Context, req CreatePlaylistRequest) (*Playlist, error)
	RenamePlaylist(ctx context.Context, ref Ref, title string) error
	DeletePlaylist(ctx context.Context, ref Ref) error
	AddTracks(ctx context.Context, playlist Ref, tracks []Ref) error
	RemoveTracks(ctx context.Context, playlist Ref, tracks []Ref) error
	SetPlaylistSubscribed(ctx context.Context, ref Ref, subscribed bool) error

	FollowArtist(ctx context.Context, ref Ref, follow bool) error
	FollowedArtists(ctx context.Context, page PageRequest) (ArtistPage, error)
	SubscribePodcast(ctx context.Context, ref Ref, subscribe bool) error
	SubscribedPodcasts(ctx context.Context, page PageRequest) (PodcastPage, error)
}

// PodcastService 是播客与节目目录。
type PodcastService interface {
	GetPodcast(ctx context.Context, ref Ref) (*Podcast, error)
	Episodes(ctx context.Context, podcast Ref, page PageRequest) (TrackPage, error)
	Recommended(ctx context.Context, page PageRequest) (PodcastPage, error)
	Hot(ctx context.Context, page PageRequest) (PodcastPage, error)
	SetEpisodeLiked(ctx context.Context, episode Ref, liked bool) error
	LikedEpisodes(ctx context.Context, episodes []Ref) (map[Ref]bool, error)
}

// CommentService 是歌曲、专辑或节目评论。
type CommentService interface {
	List(ctx context.Context, subject Ref, page PageRequest) (CommentPage, error)
	SetLiked(ctx context.Context, subject, comment Ref, liked bool) error
}

// RadioService 是无限流、私人 FM、心动模式等推荐播放。
type RadioService interface {
	Next(ctx context.Context, req RadioRequest) (TrackPage, error)
	Trash(ctx context.Context, track Ref) error
}

// MVService 是音乐视频。当前客户端尚未实现播放，只在能力位和模型中预留。
type MVService interface {
	Get(ctx context.Context, ref Ref) (*MV, error)
}

// BrowseService 是目录式浏览，主要服务于本地文件系统和自建音乐库。
// 它是独立于 MusicSource 的可选接口：调用方把源断言成 BrowseService，
// 而不是通过 MusicSource 上的访问器取得它。这样源可以直接实现本接口，
// Browse 也不会与同名的访问器冲突。
//
// BrowseRoots 列出 parent 下的集合；parent 为 nil 时列出根节点。
type BrowseService interface {
	BrowseRoots(ctx context.Context, parent *Ref) ([]Collection, error)
	Browse(ctx context.Context, req BrowseRequest) (TrackPage, error)
}

// PlaybackReporter 是播放上报、听歌打卡等可选写操作。当前网易云实现只
// 读取最近播放，没有上报；未来接入支持打卡的音源时实现该接口。
type PlaybackReporter interface {
	ReportPlayback(ctx context.Context, report PlaybackReport) error
}

// ErrorCode 是跨音源统一的错误分类。界面按分类决定是否重试、是否
// 跳过队列、是否提示登录，而不是匹配音源原始错误字符串。
type ErrorCode string

const (
	CodeUnsupported  ErrorCode = "unsupported"
	CodeUnauthorized ErrorCode = "unauthorized"
	CodeForbidden    ErrorCode = "forbidden"
	CodeNotFound     ErrorCode = "not_found"
	CodeUnavailable  ErrorCode = "unavailable"
	CodeRateLimited  ErrorCode = "rate_limited"
	CodeTemporary    ErrorCode = "temporary"
	CodeCanceled     ErrorCode = "canceled"
	CodeConfig       ErrorCode = "config"
	CodeDecode       ErrorCode = "decode"
	CodeInternal     ErrorCode = "internal"
)

// SourceError 把错误归属到具体音源和操作，并携带可重试语义。
// 聚合层应保留每个音源的错误，不能因为一个音源失败就丢弃其他结果。
type SourceError struct {
	Source    SourceID
	Op        string
	Code      ErrorCode
	Retryable bool
	// UnavailableKind splits CodeUnavailable into the reason a track cannot
	// play. It is empty for other codes and for a reason the source did not
	// name.
	UnavailableKind UnavailableKind
	Err             error
}

func (e *SourceError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		return fmt.Sprintf("%s: %s: %s", e.Source, e.Op, e.Code)
	}
	return fmt.Sprintf("%s: %s: %s: %v", e.Source, e.Op, e.Code, e.Err)
}

func (e *SourceError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (id SourceID) Private() bool { return strings.HasPrefix(string(id), "subsonic:") }

// Linked fails closed for removed or disabled private servers.
func Linked(id SourceID) bool {
	if !id.Private() {
		return true
	}
	for _, info := range DefaultRegistry().EnabledSources() {
		if info.ID == id {
			return !info.Isolated
		}
	}
	return false
}
