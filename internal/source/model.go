package source

import "time"

// TrackKind 区分普通歌曲和播客节目等可播放条目。
type TrackKind string

const (
	TrackMusic          TrackKind = "music"
	TrackPodcastEpisode TrackKind = "podcast_episode"
)

// Availability 是音源在“当前登录态”下对条目的可播放判断。
// 它不暴露网易云的 fee、privilege、st 等字段。
type Availability struct {
	Playable             bool
	RequiresLogin        bool
	RequiresSubscription bool
	RegionLocked         bool
	Reason               string
	MaxQuality           Quality
}

// Available reports whether the entry plays in full in the current session.
func (a Availability) Available() bool { return a.Playable }

// Unlockable reports whether another platform may still have a full stream.
// A taken-down, region-locked or subscription-only entry is worth asking
// about, because another platform often keeps what this one removed.
func (a Availability) Unlockable() bool { return !a.Playable }

// User 是账号、歌单创建者、播客主播等用户的统一表示。
type User struct {
	Ref       Ref
	Name      string
	AvatarURL string
	Signature string
	Followers int64
	Following int64
	WebURL    string
}

// Artist 是歌手、乐队或播客主播。
type Artist struct {
	TrackCount, AlbumCount int
	NumericID              int64
	Ref                    Ref
	Name                   string
	Aliases                []string
	AvatarURL              string
	HeaderURL              string
	Description            string
	Followers              int64
	Followed               bool
	WebURL                 string
}

// Album 是专辑、单曲唱片或播客封面所代表的合集。
type Album struct {
	NumericID   int64
	Ref         Ref
	Title       string
	Artists     []Artist
	CoverURL    string
	ReleasedAt  time.Time
	TrackCount  int
	Description string
	WebURL      string
}

// Track 是统一的可播放条目。歌曲和播客节目共用此模型，用 Kind
// 与 PodcastRef/EpisodeRef 区分；不保留网易云的 ar、al、dt、fee
// 等缩写字段。
type Track struct {
	NumericID            int64 // Secondary provider ID, when available alongside a MID.
	Ref                  Ref
	Kind                 TrackKind
	Title                string
	Aliases              []string
	Artists              []Artist
	Album                *Album
	Duration             time.Duration
	TrackNumber          int
	DiscNumber           int
	Explicit             bool
	CoverURL             string
	WebURL               string
	Description          string
	RecommendationReason string
	Availability         Availability
	PodcastRef           *Ref
	EpisodeRef           *Ref
}

// Available reports whether the track plays in full in the current session.
func (t Track) Available() bool { return t.Availability.Available() }

// Unlockable reports whether another platform may play the track in full.
// Podcast episodes and untitled entries are never looked up elsewhere.
func (t Track) Unlockable() bool {
	return t.Kind != TrackPodcastEpisode && t.Title != "" && t.Availability.Unlockable()
}

// Playlist 是歌单摘要。它的曲目列表在 PlaylistDetail 中分页返回。
type Playlist struct {
	Ref             Ref
	Title           string
	Description     string
	CoverURL        string
	Owner           User
	TrackCount      int
	PlayCount       int64
	UpdateFrequency string
	IsLiked         bool
	IsPrivate       bool
	IsSubscribed    bool
	UpdatedAt       time.Time
	WebURL          string
}

// Podcast 是播客频道。
type Podcast struct {
	Ref              Ref
	Title            string
	CoverURL         string
	Description      string
	Category         string
	Host             User
	EpisodeCount     int
	SubscriberCount  int64
	IsSubscribed     bool
	LastEpisodeTitle string
	WebURL           string
}

// CommentReply 是评论引用的上一条评论。
type CommentReply struct {
	Author  string
	Content string
}

// Comment 是歌曲、专辑或节目的评论。
type Comment struct {
	Ref       Ref
	Author    User
	Content   string
	CreatedAt time.Time
	LikeCount int
	Liked     bool
	Location  string
	Replies   []CommentReply
}

// Event 是歌手动态等社交时间线条目。
type Event struct {
	Ref           Ref
	Author        User
	CreatedAt     time.Time
	Message       string
	Pictures      []string
	LikeCount     int
	CommentCount  int
	ShareCount    int
	Track         *Track
	Album         *Album
	Artist        *Artist
	Playlist      *Playlist
	HasVideo      bool
	ForwardedText string
}

// Chart 是排行榜。TopTracks 用于榜单卡片上的前几首预览，
// 完整榜单仍通过 GetPlaylist 获取。
type Chart struct {
	Playlist  Playlist
	TopTracks []Track
}

// LyricWord 是逐字歌词的一个字或词。
type LyricWord struct {
	Start time.Duration
	End   time.Duration
	Text  string
}

// LyricLine 是一行歌词及其翻译和逐字时间。
type LyricLine struct {
	Start       time.Duration
	End         time.Duration
	Text        string
	Translation string
	Words       []LyricWord
}

// Lyric 是一个音源为某条目提供的歌词。实际歌词来源可以与条目来源
// 不同，例如网易云歌曲使用 QQ 音乐歌词；因此 Source 表示歌词来源。
type Lyric struct {
	Source         SourceID
	Track          Ref
	Lines          []LyricLine
	HasTranslation bool
	HasWordTiming  bool
}

// MV 是音乐视频的元数据。当前客户端只预留，不实现播放。
type MV struct {
	Ref      Ref
	Title    string
	Artists  []Artist
	CoverURL string
	Duration time.Duration
	Stream   *StreamInfo
}

// SearchKind 是搜索对象类型。SearchAll 用于“综合搜索”，具体返回
// 哪些类型由音源能力位决定。
type SearchKind string

const (
	SearchTracks    SearchKind = "tracks"
	SearchAlbums    SearchKind = "albums"
	SearchArtists   SearchKind = "artists"
	SearchPlaylists SearchKind = "playlists"
	SearchUsers     SearchKind = "users"
	SearchPodcasts  SearchKind = "podcasts"
	SearchAll       SearchKind = "all"
)

// RecommendKind 是推荐请求的类型。
type RecommendKind string

const (
	RecommendHome       RecommendKind = "home"
	RecommendDaily      RecommendKind = "daily"
	RecommendSimilar    RecommendKind = "similar"
	RecommendNewRelease RecommendKind = "new_release"
)

// ArtistTrackOrder 是歌手作品排序。
type ArtistTrackOrder string

const (
	ArtistTracksHot    ArtistTrackOrder = "hot"
	ArtistTracksLatest ArtistTrackOrder = "latest"
)

// RadioKind 是无限流类型。
type RadioKind string

const (
	RadioPersonal RadioKind = "personal"
	RadioHeart    RadioKind = "heart"
	RadioSimilar  RadioKind = "similar"
)

// BrowseSort 是本地或自建库的浏览排序。
type BrowseSort string

const (
	BrowseDefault  BrowseSort = ""
	BrowseByName   BrowseSort = "name"
	BrowseByArtist BrowseSort = "artist"
	BrowseByAlbum  BrowseSort = "album"
	BrowseByAdded  BrowseSort = "added"
)

// CollectionKind 是目录浏览中的集合类型。
type CollectionKind string

const (
	CollectionFolder   CollectionKind = "folder"
	CollectionLibrary  CollectionKind = "library"
	CollectionPlaylist CollectionKind = "playlist"
	CollectionAlbum    CollectionKind = "album"
)

// Collection 是 BrowseService 列出的目录、库或合集。
type Collection struct {
	Ref         Ref
	Title       string
	Kind        CollectionKind
	CoverURL    string
	TrackCount  int
	HasChildren bool
}

// PageRequest 同时支持偏移分页和游标分页。使用哪种由音源决定：
// 网易云、Subsonic 常用 Offset；本地扫描和部分自建源可用 Cursor。
type PageRequest struct {
	Offset int
	Limit  int
	Cursor string
}

// PageInfo 是分页结果。Total 小于 0 表示音源不知道总数。
type PageInfo struct {
	Offset     int
	Limit      int
	Total      int
	NextCursor string
	HasMore    bool
}

// TrackPage 是一页歌曲或节目。
type TrackPage struct {
	Items []Track
	Page  PageInfo
}

// AlbumPage 是一页专辑。
type AlbumPage struct {
	Items []Album
	Page  PageInfo
}

// PlaylistPage 是一页歌单。
type PlaylistPage struct {
	Items []Playlist
	Page  PageInfo
}

// ArtistPage 是一页歌手。
type ArtistPage struct {
	Items []Artist
	Page  PageInfo
}

// PodcastPage 是一页播客。
type PodcastPage struct {
	Items []Podcast
	Page  PageInfo
}

// CommentPage 是一页评论。Hot 只在第一页有值。
type CommentPage struct {
	Hot    []Comment
	Latest []Comment
	Page   PageInfo
}

// SearchRequest 是一次搜索。Limit 必须有限；Offset 和 Cursor
// 按音源支持的方式使用。
type SearchRequest struct {
	Query string
	Kind  SearchKind
	Page  PageRequest
}

// SearchResult 是搜索的联合结果。按 Kind 搜索时只有对应切片有值；
// 综合搜索可以同时填充多个切片，由上层决定如何展示。
type SearchResult struct {
	Source    SourceID
	Query     string
	Kind      SearchKind
	Tracks    []Track
	Albums    []Album
	Artists   []Artist
	Playlists []Playlist
	Users     []User
	Podcasts  []Podcast
	Total     int
	Page      PageInfo
}

// SearchSuggestions 是搜索框随输入给出的建议。Order 是音源推荐的
// 类型顺序；为空时由调用方决定怎么展示。
type SearchSuggestions struct {
	Tracks    []Track
	Artists   []Artist
	Albums    []Album
	Playlists []Playlist
	Order     []SearchKind
}

// AlbumDetail 是专辑及其当前页曲目。
type AlbumDetail struct {
	Album  Album
	Tracks TrackPage
}

// ArtistDetail 是歌手资料、热门歌曲和动态。
type ArtistDetail struct {
	Artist    Artist
	TopTracks []Track
	Events    []Event
}

// PlaylistDetail 是歌单及其当前页曲目。TrackRefs 用于保留未加载的
// 长歌单顺序，避免把所有曲目一次拉进内存。
type PlaylistDetail struct {
	Playlist  Playlist
	Tracks    TrackPage
	TrackRefs []Ref
}

// ArtistTracksRequest 是歌手作品分页请求。
type ArtistTracksRequest struct {
	Artist Ref
	Order  ArtistTrackOrder
	Page   PageRequest
}

// ArtistAlbumsRequest 是歌手专辑分页请求。
type ArtistAlbumsRequest struct {
	Artist Ref
	Page   PageRequest
}

// ArtistEventsRequest 是歌手动态分页请求。Account 是发布动态的账号；
// Page.Cursor 是音源的时间游标，空字符串表示从最新一条开始。
type ArtistEventsRequest struct {
	Account Ref
	Page    PageRequest
}

// EventPage 是一页动态。Page.NextCursor 是请求下一页要传回的游标，
// Page.HasMore 表示是否还有下一页。
type EventPage struct {
	Items []Event
	Page  PageInfo
}

// RecommendRequest 是推荐请求。Seed 用于“类似歌曲”和心动模式。
type RecommendRequest struct {
	Kind  RecommendKind
	Seed  *Ref
	Count int
	Page  PageRequest
}

// FeedSection 是首页混合推荐中的一段，允许音源把歌单、专辑和歌曲
// 放在同一段里。
type FeedSection struct {
	ID        string
	Title     string
	Tracks    []Track
	Albums    []Album
	Playlists []Playlist
	Charts    []Chart
}

// Recommendation 是推荐结果。Sections 用于首页，扁平切片用于每日
// 推荐、类似歌曲等单一类型请求。
type Recommendation struct {
	Kind      RecommendKind
	Tracks    []Track
	Albums    []Album
	Playlists []Playlist
	Charts    []Chart
	Sections  []FeedSection
	Page      PageInfo
}

// CreatePlaylistRequest 是创建歌单的参数。
type CreatePlaylistRequest struct {
	Title string
}

// RadioRequest 是私人 FM 或心动模式的请求。
type RadioRequest struct {
	Kind  RadioKind
	Seed  *Ref
	Start *Ref
	Count int
}

// BrowseRequest 是目录浏览请求。
type BrowseRequest struct {
	Collection Ref
	Page       PageRequest
	Filter     string
	Sort       BrowseSort
}

// PlaybackReport 是可选的播放上报数据。Source 是实际取流音源，
// 可能与 Track.Source 不同（跨源补源时）。
type PlaybackReport struct {
	Track     Ref
	Source    SourceID
	StartedAt time.Time
	Played    time.Duration
	Position  time.Duration
	Completed bool
}

// StreamRequest 是取流请求。AllowQualityFallback 为 false 时，音源不
// 得悄悄降到更低档位，应返回 CodeUnavailable。
type StreamRequest struct {
	Track                Ref
	Quality              Quality
	PreferredFormats     []AudioFormat
	AllowQualityFallback bool
}

// StreamInfo 是取流结果。URL、LocalPath 和 Delivery 共同说明如何
// 打开音频；Headers 用于需要鉴权头的直链；ExpiresAt 为零表示音源
// 不知道过期时间。
type StreamInfo struct {
	Track     Ref
	Source    SourceID
	Delivery  StreamDelivery
	URL       string
	LocalPath string
	Headers   map[string]string
	Format    AudioFormat
	Quality   Quality
	Bitrate   int
	// Gain is how many dB to change the track by to sound as loud as
	// others, and Peak its loudest sample, 1 at full scale. Zero means
	// the source did not measure it. They are kept on the stream so the
	// player can normalize without a source-private side channel.
	Gain         float64
	Peak         float64
	Size         int64
	ExpiresAt    time.Time
	RequiresAuth bool
	Transcoded   bool
	Seekable     bool
}

// AuthStatus 是登录态快照。
type AuthStatus struct {
	SignedIn     bool
	Method       AuthMethod
	User         *User
	ExpiresAt    time.Time
	NeedsRelogin bool
}

// LoginChallenge 是登录流程的第一步。扫码登录返回 Payload/URL；
// 手机号或密码登录可以只返回一个 challenge ID。
type LoginChallenge struct {
	ID        string
	Method    AuthMethod
	Payload   string
	URL       string
	ExpiresAt time.Time
}

// Credential 是用户提交的登录凭据。具体凭据只在本进程内使用，
// 不得写入日志或音源缓存。
type Credential struct {
	Method   AuthMethod
	Username string
	Password string
	Token    string
	Extra    map[string]string
}

// LoginPoll 是登录轮询结果。
type LoginPoll struct {
	State   AuthState
	User    *User
	Message string
}
