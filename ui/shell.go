package ui

// S3 三段式界面外壳：左侧栏 / 中部内容 / 底部播放栏 + 队列抽屉 + 登录遮罩。
//
// 设计约束（见 AGENTS.md、LESSON.md §五）：
//   - 所有网络请求都在 goroutine 里跑，结果经注入的 update 回主线程；
//     View 只读状态、只发起异步加载，绝不同步请求。
//   - 每个数据区块有自己的请求代号（generation），迟到的响应被丢弃，
//     快速切页/切歌单不会用旧结果覆盖新页面。
//   - Element/Context 不进入 Shell 字段，也不进入 goroutine；跨帧只保存
//     字符串/切片/枚举/队列句柄/ListState/GridState/Bitmap。
//   - 页面用自建 page 枚举，不引入路由库。
//
// 依赖方向：ui → player/api；队列以本地 Queue 接口出现，*services.Queue
// 天然满足，ui 不 import services，测试可注入假实现。

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// Queue 已在 queue.go 定义；这里补充播放器与登录的最小接口。

// PlayerControl 是播放栏需要的播放器能力；*player.Player 天然满足。
type PlayerControl interface {
	Play()
	Pause()
	Stop()
	Playing() bool
	SetVolume(v float64)
	Position() time.Duration
	Duration() time.Duration
	Seek(t time.Duration)
}

// LoginDeps 是登录编排的函数集合（services.AuthService 的适配面）。
type LoginDeps struct {
	// Start 申请二维码会话：key 用于轮询，imageDataURL 是 PNG data URL。
	Start func(ctx context.Context) (key string, imageDataURL string, err error)
	// Poll 查询扫码状态；authorized 时 services 已把凭证落盘。
	Poll func(ctx context.Context, key string) (domain.QrLoginStatus, error)
	// Logout 清除账号凭证。
	Logout func() error
	// CurrentUser 返回启动时的账号快照；未登录时 loggedIn=false。
	CurrentUser func() (nickname string, loggedIn bool)
}

// ShareTarget 是界面侧的一个分享目标（类型 + ID + 额外元数据）。真正的 app/web
// 链接与分享文案由 services 分享服务生成（ui 不 import services），这里只承接。
// Kind 取 song/album/artist/playlist/listen-together，与 services 分享类型同名。
type ShareTarget struct {
	Kind  string
	ID    string
	Query map[string]string
}

// FollowUserRow 是「我喜爱」里关注歌手/用户的界面行（关注列表经 services 适配）。
// Singer 为真时是歌手（ArtistID 有效），否则是普通用户（UserID 有效）。
type FollowUserRow struct {
	Key       string
	UserID    uint64
	ArtistID  uint64
	Nickname  string
	AvatarURL string
	Singer    bool
}

// FavoriteVideoRow 是「我喜爱」视频页签的一张视频卡。
type FavoriteVideoRow struct {
	ID         uint64
	Title      string
	Artist     string
	CoverURL   string
	DurationMS *uint64
}

// QualityBadge 是一档音质徽标（标准/高品/无损/Hi-Res 等），Available 表示当前
// 资源是否提供该档（来自 privilege_lite）。
type QualityBadge struct {
	Label     string
	Available bool
}

// SongQualityView 是歌曲音质权限视图（资料页音质徽标）。
type SongQualityView struct {
	Badges []QualityBadge
}

// SongClimaxView 是歌曲高潮段（毫秒）；零值表示没有。
type SongClimaxView struct {
	StartMS uint64
	EndMS   uint64
}

// SongRankingDetailRow 是一条上榜详情（来自 song_ranking_filter）。
type SongRankingDetailRow struct {
	Name         string
	PlatformName string
	LogoURL      string
	TopRanking   *uint64
	Count        *uint64
}

// SongRankingDetailView 是上榜详情汇总。
type SongRankingDetailView struct {
	Rows []SongRankingDetailRow
}

// PlaylistRow 是「我的歌单」的界面 view model，避免把 api DTO 泄漏进界面。// 调用方从 services.LibraryService.Playlists 的 UserPlaylist 映射。
type PlaylistRow struct {
	CloudListID uint64
	Title       string
	CoverURL    string
	SongCount   int
	// Kind 取 "owned" / "collected" / 其它；收藏歌单只列出并标注。
	Kind string
	// Revision 是歌单 list_ver，用作改名乐观锁与排序 revision。
	Revision uint64
	// SortIndex 是歌单在用户列表里的排序值，改名时原样带回。
	SortIndex int64
	// GlobalID / CreatorGlobalID 是公开歌单标识。收藏歌单的曲目只有公开
	// 端点能取到（云歌单端点对 kind=collected 返回 count=0），走
	// CreatorGlobalID（空则 GlobalID），与发现页推荐歌单同一条两跳链路。
	GlobalID        string
	CreatorGlobalID string
}

// PublicGlobalID 返回收藏歌单可用的公开标识：优先 CreatorGlobalID，
// 空则 GlobalID（对齐上游 playlist_detail.rs:120 的优先次序）。
func (r PlaylistRow) PublicGlobalID() string {
	if gid := strings.TrimSpace(r.CreatorGlobalID); gid != "" {
		return gid
	}
	return strings.TrimSpace(r.GlobalID)
}

// Collected 报告这是否是收藏歌单（服务端对该类歌单常返回 0 曲目）。
func (r PlaylistRow) Collected() bool {
	return strings.EqualFold(strings.TrimSpace(r.Kind), "collected")
}

// PlaylistTrackRow 是歌单详情的一首歌 + 写操作需要的 file_id。
// 由接线层把 services.PlaylistTrackEntry 映射而来（用 NewPlaylistTrackRow）。
type PlaylistTrackRow struct {
	Row    SearchRow
	FileID uint64
	// CollectedAt 是收藏时间（Unix 秒，0 表示服务端没给），「按收藏时间」
	// 排序用它；自建歌单也带，缺省时回落到 0（排在最后）。
	CollectedAt uint64
}

// NewPlaylistTrackRow 把一条歌曲摘要映射成歌单详情行，供接线层构造
// PlaylistTracksDetailed 的返回值（复用搜索/曲目同一套 SearchRow 映射）。
func NewPlaylistTrackRow(song domain.SongSummary, fileID uint64) PlaylistTrackRow {
	row := mapRows([]domain.SearchSong{{SongSummary: song}})[0]
	return PlaylistTrackRow{Row: row, FileID: fileID}
}

// NewPlaylistTrackRowAt 是 NewPlaylistTrackRow 加上收藏时间。
func NewPlaylistTrackRowAt(song domain.SongSummary, fileID, collectedAt uint64) PlaylistTrackRow {
	row := NewPlaylistTrackRow(song, fileID)
	row.CollectedAt = collectedAt
	return row
}

// RecentPlayRow 是「最近播放」的界面 view model：歌曲元数据 + 播放时间。
// HasMeta=false 表示歌曲缓存里没有这条记录（Song 只填了 ID），界面显示占位。
type RecentPlayRow struct {
	Song     domain.SearchSong
	PlayedAt time.Time
	Source   string
	HasMeta  bool
}

// StatEntry 是「听歌统计」榜单的一项（歌曲 / 歌手 / 专辑）。
type StatEntry struct {
	Title      string
	Subtitle   string
	CoverURL   string
	PlayCount  int64
	ListenedMS int64
}

// StatsWindow 是一个时间窗口的统计（本周或全部）。
type StatsWindow struct {
	// Since 是窗口起点（零值表示「全部时间」）。
	Since           time.Time
	TotalPlays      int64
	TotalListenedMS int64
	TopSongs        []StatEntry
	TopArtists      []StatEntry
	TopAlbums       []StatEntry
}

// StatsOverview 是「听歌统计」页的数据：两个窗口 + 最近活动。
type StatsOverview struct {
	Week   StatsWindow
	All    StatsWindow
	Recent []RecentPlayRow
}

// ShellDeps 是界面外壳的全部外部依赖。任何函数为 nil 时对应区块显示
// 「未接入」，不 panic；这既方便 Tester，也让 main.go 可以分步接线。
type ShellDeps struct {
	// ─────────────────────────── 其他（启动提示等） ───────────────────────────
	// StorageInfo 返回只读展示用的存储目录与资料库文件路径；可为 nil。
	StorageInfo func() (dir string, library string)
	// FetchCover 可选：测试注入假下载器；nil 用 HTTP 下载并缩放到 256px。
	FetchCover func(ctx context.Context, url string) ([]byte, error)
	// StartupNotice 是启动期要向用户提示的一行文本（如资料库损坏已自愈）；
	// 非空时首帧作为 toast 弹出一次，之后清空，不参与页面状态。
	StartupNotice string

	// ─────────────────────────── 搜索（首页/联想/搜索历史） ───────────────────────────
	// Search 搜索歌曲（仅首页）。SearchPage 非 nil 时优先走分页搜索。
	Search func(ctx context.Context, keyword string) ([]domain.SearchSong, error)
	// SearchPage 是带分页的搜索，优先于 Search。page 从 1 开始，返回本页结果、
	// 是否还有更多。未接入时回退到 Search（单页、不显示「加载更多」）。
	SearchPage func(ctx context.Context, keyword string, page, pageSize uint32) (songs []domain.SearchSong, hasMore bool, err error)
	// 搜索页各结果页签（按 domain.SearchKind 分页）；歌曲页签沿用 SearchPage，
	// 以下五项对应专辑/歌手/歌单/歌词/MV，nil 时对应页签显示「未接入」。
	SearchAlbums    func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error)
	SearchArtists   func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.ArtistSummary], error)
	SearchPlaylists func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.PlaylistSummary], error)
	SearchLyrics    func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.LyricHit], error)
	SearchMvs       func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.MvSummary], error)
	// 搜索页顶部三个区块
	// HotSearches 拉热搜分组；nil 时该区块显示「未接入」，搜索照常可用。
	HotSearches func(ctx context.Context) ([]domain.HotSearchGroup, error)
	// DefaultSearch 拉搜索框默认词（services.SearchService.DefaultWords 适配）。
	// nil 时不显示推荐搜索区，也不改输入框占位文案。
	DefaultSearch func(ctx context.Context) (*DefaultSearchWords, error)
	// Suggest 拉输入联想（已按分组拍平成去重后的关键词）。
	Suggest func(ctx context.Context, keyword string) ([]string, error)
	// LoadSearchHistory / RecordSearch / ClearSearchHistory 是搜索历史的读写。
	// 三者都为 nil 时历史区块显示「未接入」，不影响搜索。
	LoadSearchHistory  func() ([]string, error)
	RecordSearch       func(keyword string) ([]string, error)
	ClearSearchHistory func() error

	// ─────────────────────────── 发现页（榜单/每日/推荐歌单/新歌新碟） ───────────────────────────
	// 发现页
	Ranks          func(ctx context.Context) ([]domain.Rank, error)
	DailyRecommend func(ctx context.Context) ([]domain.SearchSong, error)
	// DailyHistory 拉每日推荐历史日期目录（services.DiscoveryService.DailyHistory 适配）。
	// nil 时不显示历史日期选择器，只保留今天的推荐。
	DailyHistory func(ctx context.Context) ([]DailyHistoryDay, error)
	// DailyHistorySongs 拉某个历史日期的曲目（services.DiscoveryService.DailyHistorySongs 适配）。
	DailyHistorySongs func(ctx context.Context, historyName, date string) ([]domain.SearchSong, error)
	// DailyMore 追加一批当日推荐（services.DiscoveryService.DailyMore 适配）。
	// nil 时不显示「追加 30」按钮。
	DailyMore    func(ctx context.Context) ([]domain.SearchSong, error)
	TopPlaylists func(ctx context.Context) ([]domain.PlaylistCard, error)
	// RankSongs 拉榜单曲目（services.DiscoveryService.RankSongs 适配）。
	RankSongs func(ctx context.Context, rankID uint64) ([]domain.SearchSong, error)
	// PublicPlaylistTracks 拉推荐歌单曲目（services.DiscoveryService.PublicPlaylistTracks 适配）。
	// 入参是卡片的 global_collection_id；内部两跳（playlist_detail → playlist_track_all）。
	PublicPlaylistTracks func(ctx context.Context, cardID string) ([]domain.SearchSong, error)
	// TopNewSongs 拉新歌（services.DiscoveryService.TopNewSongs 适配）。
	TopNewSongs func(ctx context.Context) ([]domain.SearchSong, error)
	// TopNewAlbums 拉新碟，按 chn/eur/jpn/kor 分组返回
	// （services.DiscoveryService.TopNewAlbums 适配）。
	TopNewAlbums func(ctx context.Context) ([]NewAlbumRegionRow, error)
	// HomeRecommendations 拉一批「为你推荐」（services.DiscoveryService.HomeRecommendations 适配）。
	// pageSize 是一批的条数；每次调用都应拿到新一批。nil 时区块显示「未接入」。
	HomeRecommendations func(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error)
	// StyleRecommendations 拉风格推荐与可选标签
	// （services.DiscoveryService.StyleRecommendations 适配）。
	// tagIDs 为空表示服务端的默认推荐，首次进入即此情形。
	StyleRecommendations func(ctx context.Context, tagIDs []string) (*StylePage, error)
	// EditorPlaylists 拉编辑精选歌单（services.DiscoveryService.EditorPlaylists 适配）。
	// nil 时区块显示「未接入」。
	EditorPlaylists func(ctx context.Context) ([]domain.PlaylistCard, error)
	// 私人 FM（services.PersonalFMService 适配）。
	// PersonalFMNext 取下一批 FM 歌曲（Action=play）；nil 时页面显示「未接入」。
	PersonalFMNext func(ctx context.Context) ([]FMTrack, error)
	// PersonalFMGarbage 把当前曲目标记为不喜欢（Action=garbage）；nil 时不反馈。
	// playtimeMS 是当前播放位置毫秒，服务层换算成秒回传上游。
	PersonalFMGarbage func(ctx context.Context, track FMTrack, playtimeMS uint64) error

	// ─────────────────────────── 资料库（歌单/收藏/最近播放/统计） ───────────────────────────
	// 我的 / 歌单详情
	MyPlaylists    func(ctx context.Context) ([]PlaylistRow, error)
	PlaylistTracks func(ctx context.Context, cloudListID uint64) ([]domain.SearchSong, error)
	// --- 歌单写操作（services.PlaylistWriteService 适配）---
	// PlaylistTracksDetailed 读取曲目并附带 file_id 与 revision，供自建歌单的
	// 移出/排序写操作使用；nil 时详情页退回 PlaylistTracks（只读）。
	PlaylistTracksDetailed func(ctx context.Context, cloudListID uint64) ([]PlaylistTrackRow, uint64, error)
	// CollectedPlaylistTracks 读取收藏歌单曲目（公开端点两跳，只读、无 file_id）。
	// 入参是 PlaylistRow.PublicGlobalID()；nil 时收藏歌单只显示「未接入」。
	CollectedPlaylistTracks func(ctx context.Context, globalID string) ([]PlaylistTrackRow, error)
	// CreatePlaylist 新建歌单，返回新歌单 cloud_list_id（0 表示服务端未返回 ID）。
	CreatePlaylist func(ctx context.Context, title string, private bool) (uint64, error)
	// RenamePlaylist 改名；revision 是乐观锁，sortIndex 原样带回。
	RenamePlaylist func(ctx context.Context, cloudListID uint64, title string, revision uint64, sortIndex int64) error
	// UploadPlaylistCover 上传歌单封面并更新（选文件→上传→set 一步走完），
	// 返回新封面 URL（可为空）。path 是用户选中的图片路径。
	UploadPlaylistCover func(ctx context.Context, cloudListID uint64, revision uint64, sortIndex int64, path string) (string, error)
	// PickImageFile 打开系统文件选择框挑一张图片，返回路径（用户取消时返回空串）。
	PickImageFile func() (string, error)
	// DeletePlaylist 删除歌单。
	DeletePlaylist func(ctx context.Context, cloudListID uint64) error
	// RemovePlaylistTracks 移出曲目（fileIDs 来自 PlaylistTracksDetailed）。
	RemovePlaylistTracks func(ctx context.Context, cloudListID uint64, fileIDs []uint64) error
	// SortPlaylistTracks 按 fileIDs 顺序重排曲目。
	SortPlaylistTracks func(ctx context.Context, cloudListID uint64, revision uint64, fileIDs []uint64) error
	// SetFavoriteBatch 把一批歌曲设为收藏/取消收藏（services.FavoriteService.SetLiked 适配）。
	// 服务层只读一次默认收藏歌单，再按差集批量 AddTracks / RemoveTracks。
	SetFavoriteBatch func(ctx context.Context, songs []domain.SearchSong, liked bool) (changed int, err error)
	// AddPlaylistTracks 把一批歌曲加入指定自建歌单（services.PlaylistWriteService.AddSongs 适配）。
	AddPlaylistTracks func(ctx context.Context, cloudListID uint64, songs []domain.SearchSong) error
	// --- B2：歌单分类标签 / 导入 / 歌单库排序（services.PlaylistWriteService 适配）---
	// PlaylistTags 拉歌单分类标签（Tag 分组 + 子标签）。
	PlaylistTags func(ctx context.Context) ([]PlaylistTagGroup, error)
	// PlaylistsByCategory 按标签 id 拉推荐歌单（services.DiscoveryService.TopPlaylists 适配）。
	PlaylistsByCategory func(ctx context.Context, categoryID string) ([]domain.PlaylistCard, error)
	// ImportPlaylist 用分享链接发起导入（services.PlaylistWriteService.ImportLink 适配）。
	ImportPlaylist func(ctx context.Context, url string) (*ImportTaskRow, error)
	// ImportPlaylistStatus 查询导入任务状态（services.PlaylistWriteService.ImportStatus 适配）。
	ImportPlaylistStatus func(ctx context.Context, taskIDs []uint64) ([]ImportTaskRow, error)
	// SortLibrary 重排歌单库（services.PlaylistWriteService.SortLibrary 适配）。
	SortLibrary func(ctx context.Context, targets []LibrarySortOrder) error
	// 最近播放：返回已按 SongID 去重、带歌曲元数据的记录。
	// nil 时页面显示「未接入」。limit 是原始历史窗口大小。
	RecentPlays func(ctx context.Context, limit int) ([]RecentPlayRow, error)
	// ClearPlayHistory 清空全部播放历史（页面「清空历史」二次确认后调用）。
	ClearPlayHistory func() error
	// Stats 读取听歌统计（services.StatsService.Overview 适配）。nil 时统计页显示未接入。
	Stats func(ctx context.Context) (*StatsOverview, error)
	// FavoriteTracks 读取默认收藏歌单（我喜爱的音乐）的曲目（services 适配）。
	// nil 时「我喜爱的音乐」页显示未接入。
	FavoriteTracks func(ctx context.Context) ([]domain.SearchSong, error)
	// FavoriteFollowing 读取关注歌手/用户列表（user_follow 经 services 适配，按
	// singer 拆成歌手与用户）。nil 时「我喜爱」的歌手/用户页签显示未接入。
	FavoriteFollowing func(ctx context.Context) ([]FollowUserRow, error)
	// FavoriteVideos 拉一页收藏视频（user_video_collect 经 services 适配）。
	// nil 时「我喜爱」的视频页签显示未接入。
	FavoriteVideos func(ctx context.Context, page, pageSize uint32) (*domain.Page[FavoriteVideoRow], error)
	// --- 收藏（红心）/ 计数（S24）：默认收藏歌单 + 收藏数/评论数 ---
	// ToggleFavorite 切换默认收藏歌单成员（services.FavoriteService.Toggle）；
	// nil 时红心不可用。返回切换后的收藏态。
	ToggleFavorite func(ctx context.Context, song domain.SearchSong) (bool, error)
	// FavoriteState 读初始收藏态；known=false 表示歌单未就绪（仍按未收藏显示）。
	FavoriteState func(ctx context.Context, song domain.SearchSong) (liked, known bool, err error)
	// FavoriteCount 查收藏数（按 mixsongid）；nil 时不显示。
	FavoriteCount    func(ctx context.Context, mixSongID uint64) (uint64, error)
	FavoriteClassify func(ctx context.Context) (*FavoriteClassifyView, error)

	// ─────────────────────────── 任务中心（歌单导入） ───────────────────────────
	// --- 任务中心（services.TaskService 适配）---
	// Tasks 返回当前后台任务快照；nil 时任务中心显示「未接入」。
	Tasks func() []TaskRow
	// StartImportTask 用分享链接创建歌单导入后台任务，返回任务 ID（0 表示失败）。
	StartImportTask func(url string) uint64
	// CancelTask 请求取消一个进行中的任务。
	CancelTask func(id uint64)
	// RetryTask 重试一个失败 / 已取消的任务。
	RetryTask func(id uint64)
	// RemoveTask 从列表移除一个已结束的任务。
	RemoveTask func(id uint64)

	// ─────────────────────────── 歌手·专辑 ───────────────────────────
	// 专辑详情（services.AlbumService 适配）。Songs 返回分页结果，
	// pageSize 传 0 由服务层归一化成与上游一致的默认值。
	AlbumDetail func(ctx context.Context, albumID uint64) (*AlbumInfo, error)
	AlbumSongs  func(ctx context.Context, albumID uint64, page, pageSize uint32) (*domain.Page[domain.SearchSong], error)
	// 歌手详情（services.ArtistService 适配）。Albums 返回分页专辑摘要。
	ArtistDetail func(ctx context.Context, artistID uint64) (*ArtistInfo, error)
	ArtistSongs  func(ctx context.Context, artistID uint64, page, pageSize uint32) (*domain.Page[domain.SearchSong], error)
	ArtistAlbums func(ctx context.Context, artistID uint64, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error)
	// ArtistDirectory 拉歌手分类目录（services.ArtistDirectoryService.Directory 适配）。
	// sex/category/musician 取上一页返回的 ArtistFilterRow 原值；nil 时「歌手」页显示未接入。
	ArtistDirectory func(ctx context.Context, sex, category, musician uint32) (*ArtistDirectoryPage, error)
	AlbumAudios     func(ctx context.Context, albumID uint64) (*AlbumExtraView, error)
	AudiobookSearch func(ctx context.Context, keyword string, page, pageSize uint32) ([]AlbumExtraCard, error)

	// ─────────────────────────── 歌曲长尾资料 ───────────────────────────
	// SongInfo 拉歌曲资料 + 上榜记录（services.SongInfoService.Lookup 适配）。
	// 入参是 MixSongID；nil 时「歌曲资料」页显示未接入。
	SongInfo func(ctx context.Context, albumAudioID uint64) (*SongInfo, error)
	// --- 歌曲长尾数据（services.SongExtrasService 适配）---
	// SongQuality 查歌曲音质权限（privilege_lite），用于资料页音质徽标。
	SongQuality func(ctx context.Context, hash string, albumID uint64) (*SongQualityView, error)
	// SongClimax 查歌曲高潮段（song_climax），用于播放页高潮标记。
	SongClimax func(ctx context.Context, hash string) (*SongClimaxView, error)
	// SongRankingDetail 查歌曲上榜详情（song_ranking_filter），用于资料页上榜详情。
	SongRankingDetail func(ctx context.Context, albumAudioID uint64) (*SongRankingDetailView, error)
	// ArtistImages 查歌手图片（images_audio），用于照片墙/歌手头像图源。
	ArtistImages func(ctx context.Context, hash string, albumAudioID uint64, count uint32) ([]string, error)
	// --- t6a 资料与推荐 UI（歌曲听歌足迹 / 歌手资料增强 / 评论排行 / 概念场景 /
	// 收藏智能分类 / 有声书）。全部 nil 时对应区块显示「未接入」。---
	SongExponent       func(ctx context.Context, mixSongID uint64) (*SongExponentView, error)
	ArtistProfileExtra func(ctx context.Context, artistID uint64) (*ArtistProfileExtra, error)
	ArtistHotwordSongs func(ctx context.Context, artistID uint64, word string) ([]domain.SearchSong, error)

	// ─────────────────────────── 歌词 ───────────────────────────
	// Lyrics 可选：返回定时歌词文档（services.LyricsService 适配，见 LyricDoc）。
	// 返回 nil 文档或空 Lines 都按「没有可用歌词」处理。
	Lyrics func(ctx context.Context, song domain.SearchSong) (*LyricDoc, error)
	// LyricCandidates 拉全部歌词候选（services.LyricsService.Candidates 适配），
	// 供「选择歌词」弹层展示。nil 时弹层显示未接入。
	LyricCandidates func(ctx context.Context, song domain.SearchSong) ([]LyricCandidate, error)
	// FetchLyricCandidate 下载并解码指定候选（services.LyricsService.FetchCandidate
	// 适配）。nil 时无法预览/切换候选。
	FetchLyricCandidate func(ctx context.Context, song domain.SearchSong, cand LyricCandidate) (*LyricDoc, error)
	// LoadLyricOffset / SaveLyricOffset / ClearLyricOffset 读写单曲歌词偏移（毫秒）。
	// nil 时偏移只在本次运行生效。
	LoadLyricOffset  func(songID string) (offsetMS int64, ok bool, err error)
	SaveLyricOffset  func(songID string, offsetMS int64) error
	ClearLyricOffset func(songID string) error
	// LoadLyricChoice / SaveLyricChoice / ClearLyricChoice 记住每首歌选中的歌词
	// 候选（sourceID+accessKey）。nil 时选择只在本次运行生效。
	LoadLyricChoice  func(songID string) (sourceID, accessKey string, ok bool, err error)
	SaveLyricChoice  func(songID, sourceID, accessKey string) error
	ClearLyricChoice func(songID string) error
	// LoadLyricSnap / SaveLyricSnap 读写「进度条歌词吸附」开关（默认开）。
	LoadLyricSnap func() (bool, error)
	SaveLyricSnap func(bool) error
	// LoadDesktopLyricSize / SaveDesktopLyricSize 读写桌面歌词主行字号。
	LoadDesktopLyricSize func() (int, error)
	SaveDesktopLyricSize func(int) error
	// LoadDesktopLyricStyle / SaveDesktopLyricStyle 读写桌面歌词的下一行预览、
	// 加粗与对齐方式。
	LoadDesktopLyricStyle func() (nextLine, bold bool, align int, err error)
	SaveDesktopLyricStyle func(nextLine, bold bool, align int) error
	// LoadDesktopLyricLook / SaveDesktopLyricLook 读写桌面歌词背景样式与
	// 「有翻译时也显示下一行」开关。
	LoadDesktopLyricLook func() (look string, nextAlways bool, err error)
	SaveDesktopLyricLook func(look string, nextAlways bool) error
	// LoadLyricSkin / SaveLyricSkin 读写歌词皮肤（跟随封面/素白/暖金/青碧/樱粉）。
	LoadLyricSkin func() (string, error)
	SaveLyricSkin func(string) error
	// 歌词简繁转换：LoadLyricConvert / SaveLyricConvert 读写档位（空串=关）；
	// ConvertLyricText 走 services.ConvertText 做实际转换（ui 不 import services）。
	LoadLyricConvert func() (string, error)
	SaveLyricConvert func(string) error
	ConvertLyricText func(text, profile string) string

	// ─────────────────────────── 桌面歌词窗 ───────────────────────────
	ToggleDesktopLyrics func()
	// ResizeDesktopLyrics 调整桌面歌词窗口尺寸；可为 nil（无窗口的测试视图）。
	ResizeDesktopLyrics func(w, h int)
	// DesktopLyricPosition / MoveDesktopLyrics 读写桌面歌词窗口左上角；
	// 左/上边缩放需要边改位置边改尺寸。SaveDesktopLyricWindow 一起落盘
	// 位置与尺寸；ResetDesktopLyricWindow 回到底部居中默认值。
	DesktopLyricPosition    func() (int, int)
	DesktopLyricSize        func() (int, int)
	MoveDesktopLyrics       func(x, y int)
	SaveDesktopLyricWindow  func(x, y, w, h int) error
	ResetDesktopLyricWindow func() (int, int)
	// SetDesktopLyricLock 应用锁定（鼠标穿透）并落盘。
	SetDesktopLyricLock func(on bool) error
	// SetDesktopLyricLockHotspot 在锁定按钮原位放独立小锁窗（显示/移动）；
	// ClearDesktopLyricLockHotspot 销毁它并恢复整窗命中（解锁用）。
	SetDesktopLyricLockHotspot   func(x, y, w, h int)
	ClearDesktopLyricLockHotspot func()

	// ─────────────────────────── MV/视频 ───────────────────────────
	// MV 详情/播放（services.MvService 适配）。
	// MvDetail 按视频 ID 拉详情（video_detail）；id 为空串时不请求，只用搜索摘要。
	// MvStream 按 MV hash 取直链（video_url）。MvCollect 收藏/取消收藏（collect=true 为收藏）。
	// 三者都为 nil 时 MV 页显示「未接入」，但仍展示搜索摘要。
	MvDetail  func(ctx context.Context, id string) (*MvDetail, error)
	MvStream  func(ctx context.Context, hash string) (*MvStream, error)
	MvCollect func(ctx context.Context, id uint64, collect bool) error

	// ─────────────────────────── 弹幕 ───────────────────────────
	// 弹幕（W5）：歌曲弹幕用于播放页，MV 弹幕用于 MV 页。
	// BarrageSong/BarrageVideo 读第一页（服务层固定 1/100）；nil 时显示未接入。
	// SendBarrageSong/SendBarrageVideo 单次提交，成功只代表平台已受理。
	BarrageSong      func(ctx context.Context, hash string) (*BarrageData, error)
	BarrageVideo     func(ctx context.Context, hash string) (*BarrageData, error)
	SendBarrageSong  func(ctx context.Context, hash, name, content string) error
	SendBarrageVideo func(ctx context.Context, hash, name, content string) error
	// BarrageSelfUserID 返回当前登录用户 ID 字符串；nil/未登录返回空。本人
	// 待飞弹幕也按 user_id+text 去重，与弹幕池使用同一口径。
	BarrageSelfUserID func() string
	// LoadBarrage / SaveBarrage 读写弹幕开关与外观参数；nil 时只在本次运行生效。
	LoadBarrage func() (BarragePrefs, error)
	SaveBarrage func(BarragePrefs) error

	// ─────────────────────────── 播放/队列/投屏/定时 ───────────────────────────
	// Play 完成取址 + Open + Play + 播放历史；由服务层实现。
	Play func(ctx context.Context, song domain.SearchSong) error
	// PlayEffect 用指定音效重新取址并接着当前进度播放（伴奏/原唱切换）。
	// nil 时播放页与播放栏不显示伴奏切换入口。
	PlayEffect func(ctx context.Context, song domain.SearchSong, accompanied bool) error
	// AudioOutputDevices 枚举可切换的输出设备（Linux PulseAudio/PipeWire）；
	// nil 时设置页不显示「音频输出」区块。AudioOutputSwitch 切换默认设备并
	// 持久化选择。没有后端时 Devices 返回 Available=false + 说明。
	AudioOutputDevices func(ctx context.Context) (AudioOutputState, error)
	AudioOutputSwitch  func(ctx context.Context, id string) error
	// Preload 可选：播放成功后预取下一首（player.Preload 适配）。
	Preload func(ctx context.Context, song domain.SearchSong) error
	// Queue 播放队列；nil 时 Shell 用本地队列（不持久化）。
	Queue Queue
	// Player 播放栏控制；nil 时播放栏只显示状态。
	Player PlayerControl
	// Cast 投屏（DLNA/UPnP）；nil 时不显示投屏入口。
	Cast *CastDeps
	// 定时关闭（睡眠定时）。Start 以分钟为单位起计时；Cancel 取消；
	// State 返回剩余/是否活动/是否在等曲末/动作(pause|quit)/是否播完当前曲。
	// 三者都为 nil 时「更多」弹层的定时区块显示「未接入」。
	SleepTimerStart  func(minutes int, action string, finishCurrent bool)
	SleepTimerCancel func()
	SleepTimerState  func() (remaining time.Duration, active, pending bool, action string, finishCurrent bool)

	// ─────────────────────────── 评论 ───────────────────────────
	// --- 评论（B4）：读一页 + 发/回复/删除（services.CommentWriteService 适配）---
	// Comments 读一页评论，返回评论行 + 资源 childrenid + 总数。hash 是当前歌曲
	// hash，歌曲评论主路径用作 extdata；其它资源可传空。nil 时评论区显示未接入。
	Comments func(ctx context.Context, resource, id, hash string, page, pageSize uint32) ([]CommentRow, string, uint64, error)
	// SendComment 发评论。resource 取 "music"/"album"/"playlist"；music 用 mixSongID。
	// images 是已上传的评论配图（可空）。
	SendComment func(ctx context.Context, resource, id string, mixSongID uint64, name, content string, images []CommentImage) error
	// UploadCommentImage 上传一张评论配图并返回 URL/尺寸；nil 时发图入口不出现。
	UploadCommentImage func(ctx context.Context, path string) (*CommentImage, error)
	// PickCommentImageFile 打开系统文件选择框挑一张评论图片（JPG/PNG/WebP，取消返回空串）。
	PickCommentImageFile func() (string, error)
	// ReplyComment 楼层回复。threadID 是楼层，parentID 是被回复评论（顶层空）。
	ReplyComment func(ctx context.Context, resource, id, threadID, parentID, replyUserName, replyContent, name, content string) error
	// DeleteComment 删除评论。
	DeleteComment func(ctx context.Context, resource, id, commentID, threadID string) error
	// CommentCount 查评论数（按 hash）；nil 时不显示。
	CommentCount func(ctx context.Context, hash string) (uint64, error)
	CommentsRank func(ctx context.Context, id, hash string, page, pageSize uint32, newest bool) ([]CommentRow, uint64, error)

	// ─────────────────────────── 账号/社交/资料/备份 ───────────────────────────
	// Account 拉「我的」页账号资料（services.AccountService.Overview 适配）。
	// nil 时账号卡片显示「未接入账号资料服务」，歌单列表照常可用。
	Account func(ctx context.Context) (*AccountInfo, error)
	// Asset 拉「我的」页会员/资产（services.AssetService.Overview 适配）。
	// nil 时资产区块显示「未接入会员资产服务」，歌单列表照常可用。
	Asset func(ctx context.Context) (*AssetInfo, error)
	// PurchasedSongs / PurchasedAlbums 拉已购音乐页的单曲列表与专辑网格（分页）。
	// nil 时已购页显示「未接入已购音乐服务」。
	PurchasedSongs  func(ctx context.Context, page, pageSize uint32) (*domain.Page[domain.SearchSong], error)
	PurchasedAlbums func(ctx context.Context, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error)
	// Social 是「我的主页」社交关系区（关注/粉丝/好友/访客/黑名单 + 私信）。
	// nil 时社交区显示「未接入社交服务」。
	Social *SocialDeps
	// --- 设置：账号与安全（services.AccountSecurityService 适配）---
	// DeviceSessions 拉登录设备列表；nil 时区块显示「未接入登录设备服务」。
	DeviceSessions func(ctx context.Context) ([]DeviceSession, error)
	// KickDevice 踢出一台非当前设备；nil 时不显示踢线按钮。
	KickDevice func(ctx context.Context, device DeviceSession) error
	// UpdateProfile 提交资料差分补丁；nil 时资料编辑入口不出现。
	UpdateProfile func(ctx context.Context, patch ProfilePatch) error
	// UploadAvatar 上传本地图片并返回服务端文件名；设置页头像入口已按用户
	// 要求移除，字段保留供后续账号页复用。
	UploadAvatar func(ctx context.Context, imagePath string) (string, error)
	// UpdateAvatar 用已上传的文件名更新头像；nil 时该入口不出现。
	UpdateAvatar func(ctx context.Context, fileName string) (AvatarUpdate, error)
	// --- t6b 传输线 UI ---
	// ListenRank 拉听歌排行（kind: 0=周 1=全部）。nil 时排行页显示未接入。
	ListenRank func(ctx context.Context, kind uint32) (*ListenRankView, error)
	// YouthPlayHistory 拉一页概念云历史（cursor 空=首页）。
	YouthPlayHistory func(ctx context.Context, cursor string) (*YouthHistoryPage, error)
	// LoadPreference / SavePreference 读写听歌偏好；nil 时偏好分组显示未接入。
	LoadPreference func(ctx context.Context) (*PreferenceView, error)
	SavePreference func(ctx context.Context, patch PreferencePatch) error
	// Accounts / SwitchAccount / DeleteAccount 是多账号列表与切换；nil 时不显示。
	Accounts      func() ([]AccountRow, error)
	SwitchAccount func(userID uint64) error
	DeleteAccount func(userID uint64) error
	// ImportAccount 是「实验性」粘贴导入账号；nil 时不显示该入口。
	ImportAccount func(text string) error
	// ExportBackup / ImportBackup 备份导出/导入（字节级，文件对话框在 UI 侧）。
	ExportBackup func(passphrase string) ([]byte, error)
	ImportBackup func(data []byte, passphrase string) error

	// ─────────────────────────── 云盘 ───────────────────────────
	// CloudHistory 拉一页云端播放历史（services.CloudHistoryService.Page 适配），
	// cursor 为空表示首页。nil 时最近播放页的「云端」页签显示未接入。
	CloudHistory func(ctx context.Context, cursor string) (*CloudHistoryPage, error)
	// --- 云盘（services.CloudService 适配）---
	// CloudList 拉一页云盘文件（pageSize 传 0 由服务层归一化成默认值）。
	CloudList func(ctx context.Context, page, pageSize uint32) (*CloudPage, error)
	// PlayCloud 播放一个云盘文件：走云盘自己的取址（user_cloud_url 普通签名 GET），
	// 不经过 playback 三段链。nil 时点行提示「未接入云盘播放服务」。
	PlayCloud func(ctx context.Context, track CloudTrack) error
	// DeleteCloud 删除一个云盘文件（kv_id + album_audio_id）。nil 时不显示删除按钮。
	DeleteCloud func(ctx context.Context, fileID, albumAudioID uint64) error
	// CloudUploadSupported 报告云盘上传外部传输是否可用；nil/false 时按钮提示不可用。
	CloudUploadSupported func() bool
	// CloudUpload 上传一个本地音频文件到云盘（五阶段真传输），progress 由
	// services 在后台 goroutine 回调。nil 时上传入口提示未接入。
	CloudUpload func(ctx context.Context, path string, info CloudUploadFileInfo, progress func(CloudUploadProgress)) (*CloudUploadOutcome, error)
	// PickCloudUploadFiles 打开系统文件选择框挑一个或多个音频文件（取消返回空）。
	PickCloudUploadFiles func() ([]string, error)

	// ─────────────────────────── 一起听 ───────────────────────────
	// --- 一起听（扩展 P3）---
	// 房间发现 / 创建 / 加入 / 房间综合视图 / 轮询（心跳+同步+重连）/ 离开 / 解散 /
	// 聊天开关 / 发送聊天。nil 时对应区块显示「未接入」。
	ListenTogetherRooms      func(ctx context.Context, page, pageSize uint32, tags string) (*LTDiscoverView, error)
	ListenTogetherCreate     func(ctx context.Context, name string, privacy uint8, capacity uint32) (string, error)
	ListenTogetherJoin       func(ctx context.Context, roomID string) error
	ListenTogetherRoom       func(ctx context.Context, roomID string) (*LTRoomView, error)
	ListenTogetherTick       func(ctx context.Context, roomID string, heartbeatSeconds uint64) (*LTTickView, error)
	ListenTogetherLeave      func(ctx context.Context, roomID string) error
	ListenTogetherDismiss    func(ctx context.Context, roomID string) error
	ListenTogetherUpdateChat func(ctx context.Context, roomID string, enabled bool) error
	ListenTogetherChatSend   func(ctx context.Context, roomID, text, nickname, avatarURL string) error

	// ─────────────────────────── 音效广场 ───────────────────────────
	// --- 音效广场（services.EffectsService 适配）---
	// 三分类目录：歌手音效 / 耳机专属（品牌 + 型号 + 耳机匹配）/ 音效市场。
	// 都是公开数据；nil 时对应区块显示「未接入」。
	EffectsArtist      func(ctx context.Context, page, pageSize uint32) (*EffectListPage, error)
	EffectsBrand       func(ctx context.Context, page, pageSize uint32) (*EffectBrandPage, error)
	EffectsBrandModels func(ctx context.Context, brandID uint64, page, pageSize uint32) (*EffectListPage, error)
	EffectsMatch       func(ctx context.Context) (*EffectRow, error)
	EffectsMarket      func(ctx context.Context, page, pageSize, sort uint32) (*EffectListPage, error)
	// 音效文件下载/管理：EffectsDownload 下载一个音效到本地；
	// EffectsDownloaded 列出已下载；EffectsDelete 按 ID 删除。
	EffectsDownload   func(ctx context.Context, req EffectDownloadRow) (EffectFileRow, error)
	EffectsDownloaded func() ([]EffectFileRow, error)
	EffectsDelete     func(id uint64) error
	// 音效卷积试听/应用：EffectsApplyImpulse 加载本地 .irs/.wav 脉冲响应并
	// 启用卷积（mix 为干湿比 0..1）；EffectsClearImpulse 关闭。nil 时「应用」
	// 按钮给诚实提示，不假装生效。
	EffectsApplyImpulse func(soundPath string, mix float64) error
	EffectsClearImpulse func()

	// ─────────────────────────── 听歌识曲 ───────────────────────────
	// 听歌识曲（services.AudioMatchService 适配）。三者任一为 nil 时该入口不可用：
	// AudioMatchCaptureAvailable 报告当前环境能否做系统音频采集；
	// AudioMatchListen 采集一段音频并识别；AudioMatchRecognizeFile 识别音频文件；
	// PickAudioFile 打开系统文件选择框挑音频（取消返回空串）。
	AudioMatchCaptureAvailable func() bool
	AudioMatchListen           func(ctx context.Context) (*AudioMatchResult, error)
	AudioMatchRecognizeFile    func(ctx context.Context, path string) (*AudioMatchResult, error)
	PickAudioFile              func() (string, error)

	// ─────────────────────────── 免费听 / 概念推荐 ───────────────────────────
	FreeListenScenes     func(ctx context.Context) ([]FreeListenScene, error)
	FreeListenSceneSongs func(ctx context.Context, tagID int64) ([]domain.SearchSong, error)
	// W3：免费听分页歌曲流（ai_recommend_song 无限滚动）与首页概念推荐卡
	// （discovery_card_recommend 批处理）。nil 时对应页/区块显示「未接入」。
	FreeListenSongPage func(ctx context.Context, page, pageSize uint32) (*FreeListenResult, error)
	DiscoveryCards     func(ctx context.Context) ([]DiscoveryCardView, error)

	// ─────────────────────────── 登录/用户协议 ───────────────────────────
	// Login 登录编排。
	Login LoginDeps
	// LoginMethods 额外登录方式（密码 / 验证码 / QQ / 微信）编排；全部为 nil 时只保留酷狗二维码。
	LoginMethods LoginMethodDeps
	// LoginVerification SSA 安全验证（挑战配置 / 短信回执 / 本机回环浏览器页）。
	// 全部为 nil 时登录遇到 challenge 只显示错误，不伪造验证成功。
	LoginVerification LoginVerificationDeps
	// LoadUserAgreement / SaveUserAgreement 读写「用户协议已同意」标记（首次
	// 启动弹协议对话框，同意后持久化）。nil 时不弹、视为已同意。
	LoadUserAgreement func() (bool, error)
	SaveUserAgreement func(bool) error

	// ─────────────────────────── 设置（持久化/音质/淡变/EQ/归一化/快捷键） ───────────────────────────
	// --- 设置 ---
	// Quality 读默认音质（"standard"/"higher"/"flac"）；非法值回退 standard。
	Quality func() (string, error)
	// SetQuality 写默认音质；下一次取址生效。
	SetQuality func(string) error
	// 音量偏好（store.LoadPreferences / SavePreferences 的适配）。
	LoadVolume func() (float64, error)
	SaveVolume func(volume float64) error
	// LoadLayout / SaveLayout 读写播放栏/侧栏布局自定义（顺序、隐藏、折叠）。
	// nil 时用缺省布局，改动只在本次运行生效。
	LoadLayout func() (UILayoutPrefs, error)
	SaveLayout func(UILayoutPrefs) error
	// LoadPlayMode / SavePlayMode 读写播放模式偏好（sequence/loop/single/shuffle）。
	// nil 时按顺序播放，切模式只在本次运行生效。
	LoadPlayMode func() (string, error)
	SavePlayMode func(mode string) error
	// LoadAppearance / SaveAppearance 读写「外观」：theme 取
	// system / light / dark；accent 取 ""（网易云红）/ cover / system /
	// #rrggbb。nil 时外观选择只在本次运行生效。
	LoadAppearance func() (theme, accent string, err error)
	SaveAppearance func(theme, accent string) error
	// LoadThemeBackground / SaveThemeBackground 读写主题中心的自定义背景
	// 图片路径（绝对路径；空串=无背景）。nil 时背景只在本次运行生效。
	LoadThemeBackground func() (string, error)
	SaveThemeBackground func(path string) error
	// LoadLanguage / SaveLanguage 读写界面语言（zh/en）。nil 时只影响
	// 本次运行，未覆盖文案回退中文。
	LoadLanguage func() (string, error)
	SaveLanguage func(lang string) error
	// LoadNpScene / SaveNpScene 读写 Now Playing 背景场景下标（含律动风格/火花）；
	// nil 时不持久化。
	LoadNpScene func() (scene, stageStyle int, sparks bool, err error)
	SaveNpScene func(scene, stageStyle int, sparks bool) error
	// LoadSidebarWidth / SaveSidebarWidth 读写拖宽后的侧栏像素宽；nil 时
	// 拖动只在本次运行生效。
	LoadSidebarWidth func() (int, error)
	SaveSidebarWidth func(int) error
	// LoadUiPrefs / SaveUiPrefs 读写「液态玻璃 / 动效 / 字体族 / 歌单排序」
	// 这组界面偏好；nil 时相关设置只在本次运行生效。
	LoadUiPrefs func() (glassOff bool, motionLevel int, fontFamily string, playlistSort int, err error)
	SaveUiPrefs func(glassOff bool, motionLevel int, fontFamily string, playlistSort int) error
	// LoadGlassOpacity / SaveGlassOpacity 读写液态玻璃透明度 0..100；
	// nil 时相关设置只在本次运行生效。
	LoadGlassOpacity func() (int, error)
	SaveGlassOpacity func(int) error
	// 播放行为：启动恢复上次播放 / 切歌淡入淡出。
	LoadPlaybackBehavior func() (resume, fade bool, err error)
	SavePlaybackBehavior func(resume, fade bool) error
	// SetPlaybackFade 把淡入淡出开关应用到播放内核；nil 时不生效。
	SetPlaybackFade func(bool)
	// 淡变细节：LoadCrossfade / SaveCrossfade 读写时长（毫秒）与曲线
	// （"equalPower"/"linear"）；SetCrossfade 把开关+时长+曲线一起应用到内核。
	// 任一为 nil 时对应能力降级（不持久化 / 不实时生效），设置页照常显示。
	LoadCrossfade func() (durationMS int, curve string, err error)
	SaveCrossfade func(durationMS int, curve string) error
	SetCrossfade  func(enabled bool, durationMS int, curve string)
	// 均衡器：LoadEQ / SaveEQ 读写偏好，ApplyEQ 把设置实时应用到播放内核。
	// 任一为 nil 时对应能力降级（不持久化 / 不实时生效），设置页照常显示。
	LoadEQ  func() (EQState, error)
	SaveEQ  func(EQState) error
	ApplyEQ func(EQState)
	// 音量归一化（LUFS）：LoadNormalize / SaveNormalize 读写偏好，
	// ApplyNormalize 把开关+基准+上限实时应用到播放内核。nil 时降级显示。
	LoadNormalize  func() (enabled bool, targetLUFS, maxGainDB float64, err error)
	SaveNormalize  func(enabled bool, targetLUFS, maxGainDB float64) error
	ApplyNormalize func(enabled bool, targetLUFS, maxGainDB float64)
	// 窗口快捷键自定义：动作名 → 编码后的按键（或旧版标签）。
	LoadShortcutOverrides func() (map[string]string, error)
	// 全局快捷键：启用开关 + 动作名 → MyGo 加速器；Apply 让 main 立即重注册。
	LoadGlobalShortcuts  func() (bool, map[string]string, error)
	SaveGlobalShortcuts  func(bool, map[string]string) error
	ApplyGlobalShortcuts func(bool, map[string]string)

	// ─────────────────────────── 开机自启 ───────────────────────────
	// AutostartEnabled / SetAutostart 是 Linux 开机自启开关；nil（非 Linux）时不显示。
	AutostartEnabled func() bool
	SetAutostart     func(enabled bool) error

	// ─────────────────────────── 网络增强（DoH/系统代理） ───────────────────────────
	// DoH / 系统代理 网络增强开关；nil 时不显示。
	DoHEnabled         func() bool
	SetDoH             func(enabled bool) error
	SystemProxyEnabled func() bool
	SetSystemProxy     func(enabled bool) error

	// ─────────────────────────── 更新 ───────────────────────────
	// UpdateStatus 读更新状态（MyGo updater 插件适配）；nil 时设置页不显示更新项。
	UpdateStatus func() UpdateStatus
	// CheckUpdates 打开插件自己的更新窗（用户主动检查）。开发和包管理器
	// 副本里窗口只说明不能自更新的原因。
	CheckUpdates func()
	// SetAutoUpdate / SetAutoDownload 写「自动检查」「自动下载」偏好。
	SetAutoUpdate   func(bool) error
	SetAutoDownload func(bool) error
	// Update 把状态变更送回 UI 线程（真实窗口传 win.Update）。
	// nil 时直接执行，供无窗口 Tester 使用。
	Update func(func())

	// ─────────────────────────── 插件 ───────────────────────────
	// 插件系统：一个聚合字段承载插件管理页与扩展点（页面/设置/播放栏）。
	// 各子函数为 nil 时对应功能显示「未接入」，不影响其它页面。
	Plugin PluginDeps

	// ─────────────────────────── 窗口/托盘/关闭 ───────────────────────────
	// GlobalShortcuts 返回已注册的全局快捷键及其冲突状态（设置页展示）；可为 nil。
	GlobalShortcuts func() []ShortcutInfo
	// About 返回版本/构建信息；可为空。
	About func() string
	// --- 窗口（多窗口由 main 负责，这里只暴露动作）---
	ToggleMini func()
	ShowMain   func()
	// CloseChoice 是应用内首次关窗询问框的选择结果（true=最小化到托盘）。
	CloseChoice func(minimize bool)
	Quit        func()
	// 自绘标题栏的窗口按钮（main.go 注入 *mygo.Window 的动作）。
	// 三者都为 nil 时标题栏按钮仍渲染，但点击无效（无窗口 Tester）。
	MinimizeWindow       func()
	ToggleMaximizeWindow func()
	CloseWindow          func()
	// LoadCloseToTray / SaveCloseToTray 读写「关闭主窗口时最小化到托盘」。
	// 关闭决策在 main.go（窗口生命周期），这里只负责偏好与展示。
	LoadCloseToTray       func() (bool, error)
	SaveCloseToTray       func(bool) error
	SaveShortcutOverrides func(map[string]string) error

	// ─────────────────────────── 剪贴板/分享 ───────────────────────────
	// CopyText 把文本写入系统剪贴板（接线层用 mygo.Clipboard）。nil 时复制提示失败。
	CopyText func(text string) error
	// CopyImage 把 PNG 图片写入系统剪贴板（接线层用 mygo.Clipboard）。
	// nil 时「复制图片」提示未接入，但不影响保存 PNG / 复制文本。
	CopyImage func(png []byte) error
	// ShareCopy 生成分享文案并复制到剪贴板（services 分享服务适配）。nil 时分享提示未接入。
	ShareCopy func(target ShareTarget, title string) error
	// ParseShareTarget 从文本/剪贴板内容解析分享目标（services 分享服务适配）。
	// Role nil 时「打开分享」入口不可用。
	ParseShareTarget func(text string) (ShareTarget, bool)
	// ReadClipboard 读取系统剪贴板文本（接线层用 mygo.Clipboard）。nil 时无法从剪贴板打开分享。
	ReadClipboard func() (string, error)
}

type page int

const (
	pageSearch page = iota
	pageLibrary
	pagePlaylist
	pageSettings
	// pageTracks 是曲目详情（榜单 / 推荐歌单 / 搜索结果）。返回目标记在
	// Shell.back 栈里，来源页只用于侧栏高亮。
	pageTracks
	// pageRecent 是「最近播放」页（SQLite 播放历史 + 歌曲元数据）。
	pageRecent
	// pageAlbum / pageArtist 是专辑与歌手详情页。两页可互跳，返回目标记在
	// Shell.back 栈里（见 pages_album_artist.go），不写死页号。
	pageAlbum
	pageArtist
	// pagePersonalFM 是「私人 FM」电台页（预览取批 + 上一首/不喜欢/下一首）。
	pagePersonalFM
	// pageCloud 是「云盘」页（云盘文件列表 + 云盘自己的取址播放）。
	pageCloud
	// pageArtists 是「歌手」分类目录页（artist_lists）。歌手详情仍走 pageArtist。
	pageArtists
	// pageSongInfo 是「歌曲资料」页（krm_audio + song_ranking），从播放栏进入。
	pageSongInfo
	// pagePlaylistTags 是「歌单分类」页（playlist_tags 标签筛选推荐歌单）。
	pagePlaylistTags
	// pageImportPlaylist 是「导入歌单」页（import_playlist 分享链接导入）。
	pageImportPlaylist
	// pageHome 是新的 Cloudy 首页「为你推荐」：问候语+日期、台历 deck
	// （每日推荐/为你推荐/官方榜单/私人 FM）、今日为你推荐歌单网格、官方榜单
	// 试听卡，以及本项目有端点的首页区块。应用默认落在这一页
	// （对照 Cloudy ui_pages.go:homePage）。
	pageHome
	// pageDaily 是独立的「每日推荐」页（大卡 + 完整歌曲列表）。
	pageDaily
	// pageCharts 是独立的「排行榜」页（官方榜单 + 全部榜单）。
	pageCharts
	// pageProfile 是「我的主页」个人页（账号资料 facts + 创建/收藏歌单）。
	pageProfile
	// pageStats 是「听歌统计」页（周/全部榜单 + 最近活动，数据来自本机 SQLite）。
	pageStats
	// pageFavorites 是「我喜爱的音乐」基础页（默认收藏歌单曲目 + 播放全部/多选）。
	pageFavorites
	// pageMV 是 MV 详情/播放页（从搜索页 MV 页签进入；video_detail + video_url，
	// 视频用 MyGo 系统媒体框架播放）。返回目标记在 Shell.back 栈里。
	pageMV
	// pageListenRank 是「听歌排行 / 云历史」页（t6b item1：youth_listen_rank +
	// youth_playhistory_get）。
	pageListenRank
	// pageTasks 是后台「任务中心」页（歌单导入等长任务的进度 / 重试 / 取消）。
	pageTasks
	// pagePlugins 是插件管理页（安装/启停/授权/卸载 + 声明式扩展点）。
	pagePlugins
	// pagePluginView 是插件声明的声明式渲染页（render.pages）。具体是哪
	// 个插件的哪个页面记在 Shell.pluginRenderView，侧栏按活动插件动态列出。
	pagePluginView
	// pageEffects 是「音效广场」页（effects_artist/effects_brand/
	// effects_brand_detail/effects_match/get_model）。三分类浏览 + 下载 +
	// 已下载文件管理；应用音效（卷积/VPF）待播放器 DSP。
	pageEffects
	// pageListenTogether 是「一起听」页（扩展 P3：房间/队列同步/聊天）。
	pageListenTogether
	// pageAudioMatch 是「听歌识曲」页（P3：audio_match，原始 PCM 指纹上传）。
	pageAudioMatch
	// pagePurchased 是「已购音乐」页（已购单曲列表 + 已购专辑网格，从「我的」页
	// 资产卡进入）。对照上游 Purchased/PurchasedPage.qml。
	pagePurchased
	// pageFreeListen 是「免费听」页（ai_recommend_song 无限滚动歌曲流，
	// 结果接 player.Queue 可播放）。对照上游 Discovery/FreeListenPage.qml。
	pageFreeListen
)

// Shell 是 S3 三段式界面的全部状态。字段只在 UI 线程改；队列自身线程安全。
type Shell struct {
	deps   ShellDeps
	update func(func())
	// updateGate 是 deps.Update 缺省（无窗口）时的帧线程闸门；有真实窗口时
	// 不使用。见 update_gate.go。
	updateGate updateGate

	page   page
	notice string
	// noticeToasted 已作为 toast 显示过的 notice 文本；用来避免每帧重复 AddToast。
	noticeToasted string
	menu          cloudyMenuState
	// navScroll 跟踪侧栏导航滚动，用来只在有溢出时显示上下边缘渐隐。
	navScroll ui.ScrollState

	covers *coverCache

	// atmoColor/atmoOn 是本帧的背景氛围色（当前播放封面主色 → Oklab 氛围色），
	// 在 View 开头算一次，内容区/侧栏共用，保证两边同一色调。
	atmoColor ui.Color
	atmoOn    bool

	// pal 是本帧的 Cloudy 调色板（系统亮/暗 + 封面 accent）。页面读
	// c.Theme()，Shell 的侧栏/标题栏/播放栏用 pal 拿 bg/sidebar/cardShade。
	pal palette

	// 逐帧动画/焦点状态。原先放在包级 map[*Shell] 里（按 Shell 指针累积、
	// 无锁、无清理），改为 Shell 字段：去掉全局可变状态，也不随测试进程里
	// 反复建 Shell 而累积。nil 表示尚未初始化，由各自的访问器惰性创建。
	cardMotionSt *cardMotionState // 卡片入场（motion_cards.go）
	npMorphSt    *npMorphState    // 播放页 morph（motion_nowplaying.go）
	pageSlideSt  *pageSlideState  // 页面推入（motion_page.go）
	lyricFocusSt *lyricFocusState // 歌词当前行聚焦（nowplaying_lyrics.go）

	shellSearch

	shellDiscovery

	shellLibrary

	shellDetail

	// sel 是三处歌曲列表共用的多选/批量操作状态。
	sel shellSelection

	shellTags

	shellImport

	shellTasks

	shellTracks

	shellRecent

	shellStats

	shellFavorites

	shellAccount

	shellSocial

	shellArtistDir

	shellSongInfo

	// 歌曲长尾数据：音质/高潮/上榜详情/歌手图片（定义见 songextras.go）。
	shellExtras

	shellMV

	shellBarrage

	shellNav

	shellFM

	shellCloud

	shellAlbum

	shellArtist

	shellQueue

	shellNowPlaying

	shellSettings

	shellSidebar

	shellCommand

	shellDiag

	shellPlayerBar

	shellAudioOutput

	shellLogin

	// t6a：资料与推荐线的 UI 状态（定义见 extra_state.go）。
	shellExtra

	// t6b：传输线 UI 状态（听歌排行/云历史、听歌偏好、多账号、备份、云盘上传）。
	shellTransport
	// 插件系统：管理与扩展点状态（定义见 plugin.go）。
	shellPlugins
	// 音效广场（定义见 effects.go）。
	shellEffects
	// 投屏面板状态（DLNA/UPnP）。
	shellCast
	// 扩展 P3：一起听 UI 状态。
	shellListen
	// t7：听歌识曲页状态（定义见 audiomatch.go）。
	shellAudioMatch
	// 已购音乐页状态（定义见 purchased.go）。
	purchased shellPurchased
	// W3：免费听页 + 概念推荐卡（定义见 w3_state.go）。
	shellW3
}

// NewShell 构造外壳。所有外部能力由 deps 注入；nil 依赖显示「未接入」。
// 它只做本地读取（音量、当前账号、队列当前项），不发网络请求。
func NewShell(deps ShellDeps) *Shell {
	// 字段分散在嵌入子结构里，构造后逐个赋值（s.field 经匿名嵌入提升，读写不变）。
	s := &Shell{}
	// 没有真实窗口（Tester、无窗口构造）时，用帧线程闸门代替 win.Update：
	// 后台回调排队，到下一帧开头在帧线程上执行。直接 `fn()` 会让后台
	// goroutine 与 Frame() 帧构建同时写 Shell 字段（LESSON.md §五）。
	// 闸门随 Shell 走，测试之间的排队回调不会串到下一个 Shell。
	if deps.Update == nil {
		gate := &s.updateGate
		deps.Update = func(fn func()) { gate.post(fn) }
	}
	s.desktopLyricAltIdx = -999
	s.deps = deps
	s.update = deps.Update
	s.page = pageHome
	// 启动提示（如资料库损坏自愈）作为首帧 toast 弹一次；cloudyToasts 负责去重。
	s.notice = deps.StartupNotice
	s.player = deps.Player
	s.volume = 1
	s.sleepCustomMin = 30
	s.effImpulseMix = 1 // 音效卷积默认全湿（100%）
	// 倍速 UI 初值从播放器读（默认 1x、不保调）；决定不持久化，重启回 1x。
	s.speedUI = 1
	if sp, ok := deps.Player.(interface{ Speed() float64 }); ok {
		if v := sp.Speed(); v > 0 {
			s.speedUI = v
		}
	}
	if sp, ok := deps.Player.(interface{ PreservesPitch() bool }); ok {
		s.speedPreserves = sp.PreservesPitch()
	}
	s.login = loginClosed
	s.topPick = -1
	s.artistDirSex = -1
	s.artistDirType = -1
	s.searchStatus = "输入歌名，回车或点「搜索歌曲」开始"
	// 歌词来源弹层与复制选择默认无选中（-1）。
	s.lyricSel = -1
	s.lyricSelAnchor = -1
	s.lyricSelEnd = -1
	s.covers = newCoverCache(deps.FetchCover, deps.Update)
	if s.player != nil {
		s.player.SetVolume(s.volume)
	}
	if deps.LoadVolume != nil {
		if v, err := deps.LoadVolume(); err == nil {
			s.volume = clampUnit(v)
			if s.player != nil {
				s.player.SetVolume(s.volume)
			}
		} else {
			log.Printf("ui: 读取音量偏好失败: %v", err)
		}
	}
	// 用户协议：默认视为已同意（未接线或读取失败时不挡启动）；只有明确读到
	// 未同意才在首帧弹出协议对话框（对齐上游 UserAgreementDialog）。
	s.agreementAccepted = true
	if deps.LoadUserAgreement != nil {
		if accepted, err := deps.LoadUserAgreement(); err == nil {
			s.agreementAccepted = accepted
			if !accepted {
				s.agreementOpen = true
			}
		} else {
			log.Printf("ui: 读取用户协议标记失败: %v", err)
		}
	}
	// 布局自定义：先落缺省，读到持久化再覆盖（缺省即旧界面）。
	s.applyLayoutPrefs(UILayoutPrefs{})
	if deps.LoadLayout != nil {
		if lp, err := deps.LoadLayout(); err == nil {
			s.applyLayoutPrefs(lp)
		} else {
			log.Printf("ui: 读取布局偏好失败: %v", err)
		}
	}
	if deps.Queue != nil {
		s.queue = deps.Queue
	} else {
		s.queue = newLocalQueue()
	}
	// 播放模式：队列上已有的非顺序模式优先（main.go 可能先设过），
	// 否则读偏好；坏值/读取失败一律按顺序播放，不阻断启动。
	// 注意顺序：必须在 Replace/SetIndex 之前落到队列上，否则那些操作会
	// 把当前曲记进随机模式的已播集合，导致第一轮少一首。
	s.playMode = NormalizePlayMode(s.queue.Mode())
	if s.playMode == PlayModeSequence && deps.LoadPlayMode != nil {
		if mode, err := deps.LoadPlayMode(); err == nil {
			s.playMode = NormalizePlayMode(mode)
		} else {
			log.Printf("ui: 读取播放模式偏好失败: %v", err)
		}
	}
	s.queue.SetMode(s.playMode)
	// 队列变更可能来自后台（自动续播），只触发重绘，不在回调里改元素。
	// 注意：这里会覆盖队列上已有的 OnChange；main.go 接线时不要再设第二个。
	s.queue.OnChange(func() { s.update(func() {}) })
	if song, ok := s.queue.Current(); ok {
		s.nowPlaying = song
		s.hasPlaying = true
	}
	s.quality = normalizeQuality("standard")
	if deps.Quality != nil {
		if q, err := deps.Quality(); err == nil {
			s.quality = normalizeQuality(q)
		} else {
			log.Printf("ui: 读取音质偏好失败: %v", err)
		}
	}
	s.qualityPick = qualityIndex(s.quality)
	// 外观：跟随系统为缺省；accent 空串表示跟随封面/默认色。
	if deps.LoadAppearance != nil {
		theme, accent, err := deps.LoadAppearance()
		if err != nil {
			log.Printf("ui: 读取外观偏好失败: %v", err)
		} else {
			s.themeMode = normalizeThemeMode(theme)
			s.accentHex = normalizeAccentPref(accent)
		}
	}
	s.themePick = s.themeMode
	s.language = normalizeLanguage("")
	if deps.LoadLanguage != nil {
		if lang, err := deps.LoadLanguage(); err == nil {
			s.language = normalizeLanguage(lang)
		} else {
			log.Printf("ui: 读取语言偏好失败: %v", err)
		}
	}
	s.languagePick = languageIndex(s.language)
	if deps.LoadThemeBackground != nil {
		if path, err := deps.LoadThemeBackground(); err == nil {
			s.themeBgPath = strings.TrimSpace(path)
		} else {
			log.Printf("ui: 读取自定义背景偏好失败: %v", err)
		}
	}
	if deps.LoadSidebarWidth != nil {
		if w, err := deps.LoadSidebarWidth(); err == nil {
			s.sidebarWidth = clampSidebarWidth(float32(w))
		} else {
			log.Printf("ui: 读取侧栏宽度偏好失败: %v", err)
		}
	}
	// 界面偏好：液态玻璃 / 动效 / 字体 / 歌单排序；读取失败按默认。
	if deps.LoadUiPrefs != nil {
		glass, motion, font, sort, err := deps.LoadUiPrefs()
		if err != nil {
			log.Printf("ui: 读取界面偏好失败: %v", err)
		} else {
			s.glassOff = glass
			if motion < 0 || motion > 2 {
				motion = 0
			}
			s.motionLevel = motion
			s.fontFamily = font
			if sort < 0 || sort >= len(playlistSortLabels) {
				sort = detailSortDefault
			}
			s.detailSort = sort
		}
	}
	s.glassOpacity = 60
	if deps.LoadGlassOpacity != nil {
		if v, err := deps.LoadGlassOpacity(); err == nil {
			s.glassOpacity = clampGlassOpacity(v)
		} else {
			log.Printf("ui: 读取液态玻璃透明度失败: %v", err)
		}
	}
	s.desktopLyricSize = 30
	if deps.LoadDesktopLyricSize != nil {
		if v, err := deps.LoadDesktopLyricSize(); err == nil && v >= 16 && v <= 72 {
			s.desktopLyricSize = v
		}
	}
	// 弹幕：默认关闭，外观参数取上游默认档；读到偏好再覆盖。
	s.applyBarragePrefs(BarragePrefs{Opacity: 100, Speed: 1, FontSize: 16, Density: 2, Area: 50})
	if deps.LoadBarrage != nil {
		if p, err := deps.LoadBarrage(); err == nil {
			s.applyBarragePrefs(p)
		} else {
			log.Printf("ui: 读取弹幕偏好失败: %v", err)
		}
	}
	s.desktopLyricNextLine = true
	s.desktopLyricNextAlways = false
	s.desktopLyricBold = true
	s.desktopLyricAlign = 0
	if deps.LoadDesktopLyricStyle != nil {
		if next, bold, align, err := deps.LoadDesktopLyricStyle(); err == nil {
			s.desktopLyricNextLine = next
			s.desktopLyricBold = bold
			if align < 0 || align > 3 {
				align = 0
			}
			s.desktopLyricAlign = align
		}
	}
	s.desktopLyricLook = "glass"
	if deps.LoadDesktopLyricLook != nil {
		if look, nextAlways, err := deps.LoadDesktopLyricLook(); err == nil {
			s.desktopLyricLook = normalizeDesktopLyricLook(look)
			s.desktopLyricNextAlways = nextAlways
		}
	}
	s.lyricSkin = "cover"
	if deps.LoadLyricSkin != nil {
		if v, err := deps.LoadLyricSkin(); err == nil {
			s.lyricSkin = normalizeLyricSkin(v)
		}
	}
	s.lyricSkinPick = lyricSkinIndex(s.lyricSkin)
	// 歌词简繁转换默认关；读不到偏好也按关。
	s.lyricConvert = ""
	if deps.LoadLyricConvert != nil {
		if v, err := deps.LoadLyricConvert(); err == nil {
			s.lyricConvert = normalizeLyricConvert(v)
		}
	}
	s.lyricConvertPick = lyricConvertIndex(s.lyricConvert)
	// 进度条歌词吸附默认开；读不到偏好也按开。
	s.lyricSnap = true
	if deps.LoadLyricSnap != nil {
		if v, err := deps.LoadLyricSnap(); err == nil {
			s.lyricSnap = v
		}
	}
	s.playbackResume = true
	s.fadeDurMS = 2000
	s.fadeCurveIdx = 0
	if deps.LoadPlaybackBehavior != nil {
		if resume, fade, err := deps.LoadPlaybackBehavior(); err == nil {
			s.playbackResume = resume
			s.playbackFade = fade
		}
	}
	if deps.LoadCrossfade != nil {
		if ms, curve, err := deps.LoadCrossfade(); err == nil {
			if ms >= 0 {
				s.fadeDurMS = ms
			}
			s.fadeCurveIdx = fadeCurveIndex(curve)
		}
	}
	if deps.SetCrossfade != nil {
		deps.SetCrossfade(s.playbackFade, s.fadeDurMS, fadeCurveName(s.fadeCurveIdx))
	} else if deps.SetPlaybackFade != nil {
		deps.SetPlaybackFade(s.playbackFade)
	}
	s.eq = defaultEQState()
	s.eqSlider = -1
	if deps.LoadEQ != nil {
		if eq, err := deps.LoadEQ(); err == nil {
			s.eq = eq.normalized()
		} else {
			log.Printf("ui: 读取均衡器偏好失败: %v", err)
		}
	}
	if deps.ApplyEQ != nil {
		deps.ApplyEQ(s.eq)
	}
	// 音量归一化：默认关、基准 -18 LUFS、最大增益 12 dB。
	s.normEnabled = false
	s.normTarget = -18
	s.normMaxGain = 12
	if deps.LoadNormalize != nil {
		if on, target, maxGain, err := deps.LoadNormalize(); err == nil {
			s.normEnabled = on
			s.normTarget = target
			s.normMaxGain = maxGain
		} else {
			log.Printf("ui: 读取音量归一化偏好失败: %v", err)
		}
	}
	if deps.ApplyNormalize != nil {
		deps.ApplyNormalize(s.normEnabled, s.normTarget, s.normMaxGain)
	}
	if deps.LoadShortcutOverrides != nil {
		if m, err := deps.LoadShortcutOverrides(); err == nil {
			applyShortcutOverrides(m)
		} else {
			log.Printf("ui: 读取快捷键自定义失败: %v", err)
		}
	}
	s.globalShortcutsEnabled = true
	s.globalShortcuts = defaultGlobalShortcutMap()
	if deps.LoadGlobalShortcuts != nil {
		if enabled, m, err := deps.LoadGlobalShortcuts(); err == nil {
			s.globalShortcutsEnabled = enabled
			if m != nil {
				s.globalShortcuts = m
			}
		} else {
			log.Printf("ui: 读取全局快捷键失败: %v", err)
		}
	}
	// 关闭到托盘默认关闭：读取失败也按关闭显示，与实际关闭行为一致
	// （main.go 读不到偏好时同样按关闭处理）。
	s.closeToTray = false
	if deps.LoadCloseToTray != nil {
		if on, err := deps.LoadCloseToTray(); err == nil {
			s.closeToTray = on
		} else {
			log.Printf("ui: 读取关闭到托盘偏好失败: %v", err)
		}
	}
	if deps.StorageInfo != nil {
		s.storageDir, s.storageLib = deps.StorageInfo()
	}
	if deps.About != nil {
		s.about = deps.About()
	}
	s.accountKnown = deps.Login.CurrentUser != nil
	if deps.Login.CurrentUser != nil {
		s.nickname, s.loggedIn = deps.Login.CurrentUser()
	}
	return s
}

// ShellView 返回给 mygo.NewWindow.Content 的视图（便于接线）。
func ShellView(s *Shell) func(c *ui.Context) { return s.View }

// View 构建三段式界面。每帧只读状态；首次进入发现页时异步加载数据。
