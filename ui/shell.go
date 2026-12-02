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
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
	"probe/internal/diag"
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

// PlaylistRow 是「我的歌单」的界面 view model，避免把 api DTO 泄漏进界面。
// 调用方从 services.LibraryService.Playlists 的 UserPlaylist 映射。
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
}

// NewPlaylistTrackRow 把一条歌曲摘要映射成歌单详情行，供接线层构造
// PlaylistTracksDetailed 的返回值（复用搜索/曲目同一套 SearchRow 映射）。
func NewPlaylistTrackRow(song domain.SongSummary, fileID uint64) PlaylistTrackRow {
	row := mapRows([]domain.SearchSong{{SongSummary: song}})[0]
	return PlaylistTrackRow{Row: row, FileID: fileID}
}

// RecentPlayRow 是「最近播放」的界面 view model：歌曲元数据 + 播放时间。
// HasMeta=false 表示歌曲缓存里没有这条记录（Song 只填了 ID），界面显示占位。
type RecentPlayRow struct {
	Song     domain.SearchSong
	PlayedAt time.Time
	Source   string
	HasMeta  bool
}

// ShellDeps 是界面外壳的全部外部依赖。任何函数为 nil 时对应区块显示
// 「未接入」，不 panic；这既方便 Tester，也让 main.go 可以分步接线。
type ShellDeps struct {
	// Search 搜索歌曲（仅首页）。SearchPage 非 nil 时优先走分页搜索。
	Search func(ctx context.Context, keyword string) ([]domain.SearchSong, error)
	// SearchPage 是带分页的搜索，优先于 Search。page 从 1 开始，返回本页结果、
	// 是否还有更多。未接入时回退到 Search（单页、不显示「加载更多」）。
	SearchPage func(ctx context.Context, keyword string, page, pageSize uint32) (songs []domain.SearchSong, hasMore bool, err error)
	// Play 完成取址 + Open + Play + 播放历史；由服务层实现。
	Play func(ctx context.Context, song domain.SearchSong) error
	// Preload 可选：播放成功后预取下一首（player.Preload 适配）。
	Preload func(ctx context.Context, song domain.SearchSong) error
	// Queue 播放队列；nil 时 Shell 用本地队列（不持久化）。
	Queue Queue
	// Player 播放栏控制；nil 时播放栏只显示状态。
	Player PlayerControl

	// 发现页
	Ranks          func(ctx context.Context) ([]rankcatalog.Rank, error)
	DailyRecommend func(ctx context.Context) ([]domain.SearchSong, error)
	TopPlaylists   func(ctx context.Context) ([]playlistcard.PlaylistCard, error)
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
	EditorPlaylists func(ctx context.Context) ([]playlistcard.PlaylistCard, error)

	// 私人 FM（services.PersonalFMService 适配）。
	// PersonalFMNext 取下一批 FM 歌曲（Action=play）；nil 时页面显示「未接入」。
	PersonalFMNext func(ctx context.Context) ([]FMTrack, error)
	// PersonalFMGarbage 把当前曲目标记为不喜欢（Action=garbage）；nil 时不反馈。
	// playtimeMS 是当前播放位置毫秒，服务层换算成秒回传上游。
	PersonalFMGarbage func(ctx context.Context, track FMTrack, playtimeMS uint64) error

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

	// 我的 / 歌单详情
	MyPlaylists    func(ctx context.Context) ([]PlaylistRow, error)
	PlaylistTracks func(ctx context.Context, cloudListID uint64) ([]domain.SearchSong, error)
	// Account 拉「我的」页账号资料（services.AccountService.Overview 适配）。
	// nil 时账号卡片显示「未接入账号资料服务」，歌单列表照常可用。
	Account func(ctx context.Context) (*AccountInfo, error)
	// Asset 拉「我的」页会员/资产（services.AssetService.Overview 适配）。
	// nil 时资产区块显示「未接入会员资产服务」，歌单列表照常可用。
	Asset func(ctx context.Context) (*AssetInfo, error)
	// ReportGradeProgress 上报听歌时长（services.AssetService.ReportGradeProgress 适配）。
	// 界面目前不主动调用，留给播放/同步层接线；nil 不做任何事。
	ReportGradeProgress func(ctx context.Context, baselineSeconds, incrementSeconds uint64) error

	// --- 歌单写操作（services.PlaylistWriteService 适配）---
	// PlaylistTracksDetailed 读取曲目并附带 file_id 与 revision，供自建歌单的
	// 移出/排序写操作使用；nil 时详情页退回 PlaylistTracks（只读）。
	PlaylistTracksDetailed func(ctx context.Context, cloudListID uint64) ([]PlaylistTrackRow, uint64, error)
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

	// --- B2：歌单分类标签 / 导入 / 歌单库排序（services.PlaylistWriteService 适配）---
	// PlaylistTags 拉歌单分类标签（Tag 分组 + 子标签）。
	PlaylistTags func(ctx context.Context) ([]PlaylistTagGroup, error)
	// PlaylistsByCategory 按标签 id 拉推荐歌单（services.DiscoveryService.TopPlaylists 适配）。
	PlaylistsByCategory func(ctx context.Context, categoryID string) ([]playlistcard.PlaylistCard, error)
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
	// CloudHistory 拉一页云端播放历史（services.CloudHistoryService.Page 适配），
	// cursor 为空表示首页。nil 时最近播放页的「云端」页签显示未接入。
	CloudHistory func(ctx context.Context, cursor string) (*CloudHistoryPage, error)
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

	// Lyrics 可选：返回定时歌词文档（services.LyricsService 适配，见 LyricDoc）。
	// 返回 nil 文档或空 Lines 都按「没有可用歌词」处理。
	Lyrics func(ctx context.Context, song domain.SearchSong) (*LyricDoc, error)

	// SongInfo 拉歌曲资料 + 上榜记录（services.SongInfoService.Lookup 适配）。
	// 入参是 MixSongID；nil 时「歌曲资料」页显示未接入。
	SongInfo func(ctx context.Context, albumAudioID uint64) (*SongInfo, error)

	// --- 评论（B4）：读一页 + 发/回复/删除（services.CommentWriteService 适配）---
	// Comments 读一页评论，返回评论行 + 资源 childrenid + 总数。nil 时评论区显示未接入。
	Comments func(ctx context.Context, resource, id string, page, pageSize uint32) ([]CommentRow, string, uint64, error)
	// SendComment 发评论。resource 取 "music"/"album"/"playlist"；music 用 mixSongID。
	SendComment func(ctx context.Context, resource, id string, mixSongID uint64, name, content string) error
	// ReplyComment 楼层回复。threadID 是楼层，parentID 是被回复评论（顶层空）。
	ReplyComment func(ctx context.Context, resource, id, threadID, parentID, replyUserName, replyContent, name, content string) error
	// DeleteComment 删除评论。
	DeleteComment func(ctx context.Context, resource, id, commentID, threadID string) error

	// --- 收藏（红心）/ 计数（S24）：默认收藏歌单 + 收藏数/评论数 ---
	// ToggleFavorite 切换默认收藏歌单成员（services.FavoriteService.Toggle）；
	// nil 时红心不可用。返回切换后的收藏态。
	ToggleFavorite func(ctx context.Context, song domain.SearchSong) (bool, error)
	// FavoriteState 读初始收藏态；known=false 表示歌单未就绪（仍按未收藏显示）。
	FavoriteState func(ctx context.Context, song domain.SearchSong) (liked, known bool, err error)
	// FavoriteCount 查收藏数（按 mixsongid）；nil 时不显示。
	FavoriteCount func(ctx context.Context, mixSongID uint64) (uint64, error)
	// CommentCount 查评论数（按 hash）；nil 时不显示。
	CommentCount func(ctx context.Context, hash string) (uint64, error)

	// --- MV/视频（D 批，services.VideoService 适配）---
	// MVCollected 列出收藏的 MV（user_video_collect）。
	MVCollected func(ctx context.Context, page, pageSize uint32) ([]MVRow, error)
	// MVOpenURL 按可播 hash 取直链（video_url，MP4）。
	MVOpenURL func(ctx context.Context, hash string) (string, error)
	// MVOpenPlayer 用直链创建 ui/video 播放器（main 用 video.OpenURL）。
	MVOpenPlayer func(url string) (*ui.VideoPlayer, error)
	// MVCollect / MVUncollect 收藏/取消收藏（mv_collect / mv_collect_del）。
	MVCollect   func(ctx context.Context, videoID uint64) error
	MVUncollect func(ctx context.Context, videoID uint64) error
	// MVFullscreen 切换全屏（窗口级，可选）。
	MVFullscreen func()

	// --- 云盘（services.CloudService 适配）---
	// CloudList 拉一页云盘文件（pageSize 传 0 由服务层归一化成默认值）。
	CloudList func(ctx context.Context, page, pageSize uint32) (*CloudPage, error)
	// PlayCloud 播放一个云盘文件：走云盘自己的取址（user_cloud_url 普通签名 GET），
	// 不经过 playback 三段链。nil 时点行提示「未接入云盘播放服务」。
	PlayCloud func(ctx context.Context, track CloudTrack) error
	// DeleteCloud 删除一个云盘文件（kv_id + album_audio_id）。nil 时不显示删除按钮。
	DeleteCloud func(ctx context.Context, fileID, albumAudioID uint64) error

	// Login 登录编排。
	Login LoginDeps
	// LoginMethods 额外登录方式（QQ / 微信）编排；全部为 nil 时只保留酷狗二维码。
	LoginMethods LoginMethodDeps

	// --- 设置 ---
	// Quality 读默认音质（"standard"/"higher"/"flac"）；非法值回退 standard。
	Quality func() (string, error)
	// SetQuality 写默认音质；下一次取址生效。
	SetQuality func(string) error
	// GetConvertProfile / SetConvertProfile 读/写简繁转换 profile（空=关闭）；
	// 取值见 services.ConvertProfiles（s2t/t2s/s2tw/s2hk/s2t-variants）。
	GetConvertProfile func() (string, error)
	SetConvertProfile func(string) error
	// CheckUpdate 查询 GitHub Releases 最新版本（services.UpdateService.Check 适配）。
	CheckUpdate func(ctx context.Context) (*UpdateInfo, error)
	// OpenExternal 用系统默认程序打开 URL（下载页）。
	OpenExternal func(url string) error
	// StorageInfo 返回只读展示用的存储目录与资料库文件路径；可为 nil。
	StorageInfo func() (dir string, library string)
	// CopyText 把文本写入系统剪贴板（设置页「复制路径」用）；可为 nil。
	CopyText func(text string) error
	// GlobalShortcuts 返回已注册的全局快捷键及其冲突状态（设置页展示）；可为 nil。
	GlobalShortcuts func() []ShortcutInfo
	// About 返回版本/构建信息；可为空。
	About func() string

	// --- 窗口（多窗口由 main 负责，这里只暴露动作）---
	ToggleMini          func()
	ToggleDesktopLyrics func()
	ShowMain            func()
	Quit                func()

	// 自绘标题栏的窗口按钮（main.go 注入 *mygo.Window 的动作）。
	// 三者都为 nil 时标题栏按钮仍渲染，但点击无效（无窗口 Tester）。
	MinimizeWindow       func()
	ToggleMaximizeWindow func()
	CloseWindow          func()

	// LoadCloseToTray / SaveCloseToTray 读写「关闭主窗口时最小化到托盘」。
	// 关闭决策在 main.go（窗口生命周期），这里只负责偏好与展示。
	LoadCloseToTray func() (bool, error)
	SaveCloseToTray func(bool) error

	// 音量偏好（store.LoadPreferences / SavePreferences 的适配）。
	LoadVolume func() (float64, error)
	SaveVolume func(volume float64) error

	// LoadPlayMode / SavePlayMode 读写播放模式偏好（sequence/loop/single/shuffle）。
	// nil 时按顺序播放，切模式只在本次运行生效。
	LoadPlayMode func() (string, error)
	SavePlayMode func(mode string) error

	// LoadAppearance / SaveAppearance 读写「外观」：theme 取
	// system / light / dark，accent 取 #rrggbb（空串=跟随封面或默认色）。
	// nil 时外观选择只在本次运行生效。
	LoadAppearance func() (theme, accent string, err error)
	SaveAppearance func(theme, accent string) error

	// LoadNpScene / SaveNpScene 读写 Now Playing 背景场景下标（含律动风格/火花）；
	// nil 时不持久化。
	LoadNpScene func() (scene, stageStyle int, sparks bool, err error)
	SaveNpScene func(scene, stageStyle int, sparks bool) error

	// LoadSidebarWidth / SaveSidebarWidth 读写拖宽后的侧栏像素宽；nil 时
	// 拖动只在本次运行生效。
	LoadSidebarWidth func() (int, error)
	SaveSidebarWidth func(int) error

	// --- 设置：账号与安全（services.AccountSecurityService 适配）---
	// DeviceSessions 拉登录设备列表；nil 时区块显示「未接入登录设备服务」。
	DeviceSessions func(ctx context.Context) ([]DeviceSession, error)
	// KickDevice 踢出一台非当前设备；nil 时不显示踢线按钮。
	KickDevice func(ctx context.Context, device DeviceSession) error
	// UpdateProfile 提交资料差分补丁；nil 时资料编辑入口不出现。
	UpdateProfile func(ctx context.Context, patch ProfilePatch) error
	// UploadAvatar 上传本地图片并返回服务端文件名；传输未接入时返回
	// apierr.KindUnsupported，界面显示「当前环境不支持」。
	UploadAvatar func(ctx context.Context, imagePath string) (string, error)
	// UpdateAvatar 用已上传的文件名更新头像；nil 时该入口不出现。
	UpdateAvatar func(ctx context.Context, fileName string) (AvatarUpdate, error)

	// FetchCover 可选：测试注入假下载器；nil 用 HTTP 下载并缩放到 256px。
	FetchCover func(ctx context.Context, url string) ([]byte, error)

	// Update 把状态变更送回 UI 线程（真实窗口传 win.Update）。
	// nil 时直接执行，供无窗口 Tester 使用。
	Update func(func())
}

type page int

const (
	pageDiscover page = iota
	pageSearch
	pageLibrary
	pagePlaylist
	pageSettings
	// pageTracks 是发现页来源的曲目详情（榜单 / 推荐歌单）。返回目标是发现页，
	// 与「我的歌单」的 pagePlaylist 分开，避免返回时串到歌单库。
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
	// pageMV 是「MV」页（收藏 MV 列表 + ui/video 播放）。
	pageMV
)

// Shell 是 S3 三段式界面的全部状态。字段只在 UI 线程改；队列自身线程安全。
type Shell struct {
	deps   ShellDeps
	update func(func())

	page   page
	notice string
	// noticeToasted 已作为 toast 显示过的 notice 文本；用来避免每帧重复 AddToast。
	noticeToasted string
	menu          cloudyMenuState
	// navScroll 跟踪侧栏导航滚动，用来只在有溢出时显示上下边缘渐隐。
	navScroll ui.ScrollState

	// --- 搜索 ---
	query         string
	searchKeyword string
	results       []SearchRow
	searchState   searchState
	searchStatus  string
	searchGen     uint64
	searchList    ui.ListState
	// searchCommitted 表示当前输入已经提交过搜索：此时隐藏联想区，把空间
	// 留给结果；用户再次改动输入时复位。
	searchCommitted bool
	// searchStarted 让热搜/历史只在第一次进入搜索页时加载。
	searchStarted bool
	// 搜索结果分页（SearchPage 接入时生效）：searchPage 是已加载到第几页，
	// searchHasMore 表示还有下一页，searchLoadingMore 表示正在追加，
	// searchMoreGen 作废过期的「加载更多」响应。
	searchPageNum     uint32
	searchHasMore     bool
	searchLoadingMore bool
	searchMoreGen     uint64

	// 热搜
	hotGroups []domain.HotSearchGroup
	hotState  searchState
	hotErr    string
	hotGen    uint64

	// 搜索框默认词（search_default）：Main 兼作输入框占位文案。
	searchDefaultWords []string
	searchDefaultMain  string
	searchDefaultState searchState
	searchDefaultErr   string
	searchDefaultGen   uint64

	// 搜索历史（最新在前，上限由 store 统一为 20 条）
	history      []string
	historyState searchState
	historyErr   string
	historyGen   uint64

	// 输入联想：suggestInput 是最近一次比对过的关键词，suggestPending 非空
	// 表示防抖尚未到期；截止时间用 UI 时钟（c.Now）计算，Tester 可推进。
	suggestInput    string
	suggestPending  string
	suggestDeadline time.Time
	suggestWords    []string
	suggestState    searchState
	suggestErr      string
	suggestGen      uint64

	// --- 发现 ---
	discoveryStarted bool
	ranks            []rankcatalog.Rank
	rankState        searchState
	rankErr          string
	rankGen          uint64

	daily      []SearchRow
	dailyState searchState
	dailyErr   string
	dailyGen   uint64

	topCards []playlistcard.PlaylistCard
	topState searchState
	topErr   string
	topGen   uint64
	topGrid  ui.GridState
	topPick  int

	// 新歌（top_song）：与每日推荐同一套行渲染，点行播放。
	newSongs     []SearchRow
	newSongState searchState
	newSongErr   string
	newSongGen   uint64

	// 新碟（top_album）：四个地区分组 + 地区选择（默认「全部」）。
	newAlbumRegions []NewAlbumRegionRow
	newAlbumState   searchState
	newAlbumErr     string
	newAlbumGen     uint64
	newAlbumRegion  int // 地区选择器下标，0 = 全部
	newAlbumGrid    ui.GridState
	newAlbumPick    int

	// 为你推荐（home_discover）：一次 4 首，可「换一批」追加。
	homeRows      []SearchRow
	homeState     searchState
	homeErr       string
	homeGen       uint64
	homeSeen      map[string]struct{} // 已出现过的 Song ID（append 去重，replace 清空）
	homeAppending bool
	homeMoreGen   uint64
	homeNote      string // 追加结果提示（没有新歌 / 失败原因）

	// 风格推荐（everyday_style_recommend）：标签多选，改动即按当前选择重拉。
	styleGroups []StyleTagGroupRow
	styleRows   []SearchRow
	styleState  searchState
	styleErr    string
	styleGen    uint64

	// 编辑精选（top_ip）：推荐歌单同构的卡片网格。
	editorCards []playlistcard.PlaylistCard
	editorState searchState
	editorErr   string
	editorGen   uint64
	editorGrid  ui.GridState
	editorPick  int

	// --- 我的歌单 ---
	playlists    []PlaylistRow
	libraryState searchState
	libraryErr   string
	libraryGen   uint64
	libraryList  ui.ListState
	// libraryCreating / libraryBusy 控制「新建歌单」对话框与提交中禁用。
	libraryCreating  bool
	libraryBusy      bool
	newPlaylistTitle string
	// importDialogOpen 是「导入歌单」对话框（与侧栏的导入页共用 importURL/submitImport）。
	importDialogOpen bool

	// --- 歌单详情 ---
	detailRow    PlaylistRow
	detailTracks []SearchRow
	detailFiles  []uint64 // 与 detailTracks 对齐的 file_id；nil 表示未知（只读）
	detailState  searchState
	detailErr    string
	detailGen    uint64
	detailList   ui.ListState
	// detailRevision 来自曲目读取的 list_ver，供排序乐观锁；0 时回落 detailRow.Revision。
	detailRevision uint64
	// detailBusy 表示一次写操作（改名/删除/移出/排序）正在进行，禁用按钮防重复提交。
	detailBusy bool
	// detailRenaming / detailDeleteConfirm 是重命名输入、删除二次确认的界面态。
	detailRenaming      bool
	detailRenameInput   string
	detailDeleteConfirm bool

	// --- 歌单分类标签（playlist_tags）---
	tagLoaded    bool
	tagGroups    []PlaylistTagGroup
	tagState     searchState
	tagErr       string
	tagGen       uint64
	tagSelected  string // 当前选中的子标签 id
	tagCards     []playlistcard.PlaylistCard
	tagCardState searchState
	tagCardErr   string
	tagCardGen   uint64
	tagCardGrid  ui.GridState
	tagCardPick  int

	// --- 导入歌单（import_playlist）---
	importURL        string
	importState      searchState
	importErr        string
	importTask       *ImportTaskRow
	importStatusRows []ImportTaskRow
	importStatusErr  string
	importBusy       bool

	// --- 歌单库排序（playlist_sort）---
	librarySortMode bool
	librarySortBusy bool

	// --- 发现页曲目详情（榜单 / 推荐歌单）---
	tracksKind     string // "榜单" / "歌单"，只用于空态文案
	tracksTitle    string
	tracksSubtitle string
	tracksRows     []SearchRow
	tracksState    searchState
	tracksErr      string
	tracksGen      uint64
	tracksList     ui.ListState
	tracksBack     page // 返回目标页（发现页）

	// --- 最近播放 ---
	recentRows         []RecentPlayRow
	recentState        searchState
	recentErr          string
	recentGen          uint64
	recentList         ui.ListState
	recentClearConfirm bool // 「清空历史」二次确认：true 时操作行显示确认/取消

	// --- 云端播放历史（user_history，最近播放页的第二个页签）---
	recentTab           int // 0 = 本机，1 = 云端
	cloudHistoryRows    []CloudHistoryItem
	cloudHistoryState   searchState
	cloudHistoryErr     string
	cloudHistoryGen     uint64
	cloudHistoryList    ui.ListState
	cloudHistoryCursor  string
	cloudHistoryHasMore bool
	cloudHistoryMore    bool // 正在加载下一页
	cloudHistoryMoreErr string

	// --- 「我的」账号资料（user_detail + user_info + user_vip_detail）---
	accountInfo  *AccountInfo
	accountState searchState
	accountErr   string
	accountGen   uint64

	// --- 「我的」会员 / 资产（B1：6 个端点合并）---
	assetInfo  *AssetInfo
	assetState searchState
	assetErr   string
	assetGen   uint64

	// --- 歌手分类目录（artist_lists）---
	artistDir      *ArtistDirectoryPage
	artistDirState searchState
	artistDirErr   string
	artistDirGen   uint64
	artistDirSex   int // SexFilters 下标
	artistDirType  int // TypeFilters 下标
	artistDirList  ui.ListState

	// --- 歌曲资料（krm_audio + song_ranking）---
	songInfo       *SongInfo
	songInfoState  searchState
	songInfoErr    string
	songInfoGen    uint64
	songInfoSongID uint64

	// --- 评论（B4，挂在歌曲资料页）---
	comments           []CommentRow
	commentsResourceID string
	commentState       searchState
	commentErr         string
	commentGen         uint64
	commentTotal       uint64
	commentPage        uint32
	commentHasMore     bool
	commentLoadingMore bool
	commentInput       string
	commentBusy        bool
	commentReplyActive bool
	commentReplyTarget CommentRow
	commentReplyInput  string
	commentDeleteID    string // 非空表示等待二次确认删除该评论

	// --- MV/视频（D 批）---
	mvRows      []MVRow
	mvState     searchState
	mvErr       string
	mvGen       uint64
	mvCurrent   *MVRow
	mvPlayer    *ui.VideoPlayer
	mvURL       string
	mvBusy      bool
	mvCollected bool
	mvPlaying   bool
	mvSeek      float64
	// --- 返回 / 前进栈（详情页互跳；标题栏按钮驱动）---
	back    []navTarget
	forward []navTarget

	// winMaximized 是窗口最大化状态的界面副本：由 main.go 的
	// OnMaximize/OnUnmaximize 经 SetWindowMaximized 更新，只用于切图标。
	winMaximized bool

	// --- 私人 FM ---
	fmTracks []FMTrack
	fmIndex  int
	fmState  searchState
	fmErr    string
	fmGen    uint64

	// --- 云盘 ---
	cloudRows          pagedRows[CloudTrack]
	cloudGen           uint64
	cloudQuota         CloudQuota
	cloudPlaying       bool   // 当前播放是否来自云盘（阻止队列同步覆盖 nowPlaying）
	cloudDeleteConfirm uint64 // 待二次确认删除的 file_id（0 表示无）
	cloudBusy          bool   // 删除进行中

	// --- 专辑详情 ---
	albumID        uint64
	albumTitle     string
	albumInfo      *AlbumInfo
	albumInfoState searchState
	albumInfoErr   string
	albumGen       uint64
	albumSongs     pagedRows[SearchRow]
	albumSongGen   uint64

	// --- 歌手详情 ---
	artistID        uint64
	artistName      string
	artistInfo      *ArtistInfo
	artistInfoState searchState
	artistInfoErr   string
	artistGen       uint64
	artistTab       int
	artistSongs     pagedRows[SearchRow]
	artistSongGen   uint64
	artistAlbums    pagedRows[domain.AlbumSummary]
	artistAlbumGen  uint64

	// --- 队列抽屉 / 歌词 ---
	queueOpen bool
	queueList ui.ListState

	// Now Playing 全屏层：npBackground 取八景之一，npTab 为五个页签之一，
	// npStageStyle 是律动页风格（0流光 1云阶 2倾诉），npSparks 是火花开关，
	// npComments 是右侧评论抽屉。
	npOpen       bool
	npClosing    bool
	npBackground int
	npTab        int
	npStageStyle int
	npSparks     bool
	npComments   bool
	// npPointerAt 记录指针是否在窗口内、最后一次移动的时间，用于控件收拢；
	// npCalm 在指针离开或静止后置 true。
	npLastMove time.Time
	npCalm     bool
	// npDrift 记录背景漂移的秒数（播放时递增，暂停停住）。
	npDrift     float64
	npBass      float32
	npLastFrame time.Time
	npSceneLoad bool
	npPillX     float32
	npPillW     float32
	// 背景缓存：半分辨率 canvas，30fps 重绘，逐帧只做一次放大贴图（省 GPU/CPU）。
	npBgCanvas *ui.Canvas
	npBgAt     time.Time
	npBgScene  int
	npBgAccent ui.Color
	// 选歌封面墙：滚动/拖拽/过滤查询。
	npWall wallState
	// 歌词页右列滚动与当前行。
	npLyricScroll ui.ScrollState
	npLyricAt     int
	// 分析页视图模型（缓存的频段/瀑布/响度等）。
	an npAnalysisView
	// 当前曲目的收藏/评论数（评论区状态见 comment* 字段）。
	npLiked      bool
	npFavKnown   bool
	npFavCount   uint64
	npCommentCnt uint64
	npCountsGen  uint64
	npFavBusy    bool
	npCountsAt   time.Time
	npCountsSong string

	lyricsOpen   bool
	lyricDoc     *LyricDoc
	lyricsState  searchState
	lyricsErr    string
	lyricsGen    uint64
	lyricsSongID string

	// --- 设置 ---
	quality        string
	qualityPick    int
	convertProfile string
	convertPick    int
	// 外观：themeMode 0=跟随系统 1=亮 2=暗；chosenAccent 非透明时覆盖封面色。
	themeMode    int
	themePick    int
	accentHex    string
	chosenAccent ui.Color
	// glassOff 关闭液态玻璃（Cloudy 的 settings.opaque），面板改用实色。
	glassOff bool
	// motionLevel 动效档位：0=完整 1=简洁 2=关闭（Cloudy docs/ui.md）。
	motionLevel int
	// 字体族（空串=跟随系统）与字体选择对话框。
	fontFamily string
	fontOpen   bool

	// 侧栏：0 宽表示默认 232；collapsed 时退成 64 的图标条。
	sidebarWidth     float32
	sidebarCollapsed bool
	sideDragging     bool

	// Ctrl+K 命令面板。
	cmdOpen      bool
	cmdQuery     string
	cmdSelected  int
	updateState  searchState
	updateInfo   *UpdateInfo
	updateErr    string
	updateBusy   bool
	closeToTray  bool
	storageDir   string
	storageLib   string
	about        string
	accountKnown bool

	// --- 设置：诊断（崩溃记录只读缓存 + 导出状态） ---
	crashRecords []diag.CrashRecord
	crashLoaded  bool
	crashErr     string
	exportBusy   bool

	// --- 设置：账号与安全 ---
	devices           []DeviceSession
	deviceState       searchState
	deviceErr         string
	deviceGen         uint64
	deviceKickConfirm string
	deviceKickBusy    bool
	profileName       string
	profileSignature  string
	profileBirthday   string
	profileBusy       bool
	profileGen        uint64
	avatarPath        string
	avatarFile        string
	avatarBusy        bool
	avatarGen         uint64

	// --- 播放栏 ---
	queue       Queue
	player      PlayerControl
	volume      float64
	volumeDirty bool
	miniSeek    float64
	seekValue   float64
	seeking     bool
	nowPlaying  domain.SearchSong
	hasPlaying  bool
	playErr     string
	playGen     uint64
	// playMode 是队列播放模式的界面副本，只用于渲染与切模式；
	// 真值在队列上（Queue.Mode/SetMode），这样自动续播也走同一份状态。
	playMode string

	// --- 账号 / 登录 ---
	loggedIn  bool
	nickname  string
	avatarURL string

	loginOpen   bool
	login       loginState
	loginKey    string
	loginQR     *ui.Bitmap
	loginStatus string
	loginGen    uint64
	loginStop   chan struct{}

	// B3：登录方式切换（0=酷狗二维码, 1=QQ, 2=微信）与其临时状态。
	loginMethod      int
	loginMethodIndex int
	qqLogin          qqLoginState
	wxKey            string

	covers *coverCache

	// atmoColor/atmoOn 是本帧的背景氛围色（当前播放封面主色 → Oklab 氛围色），
	// 在 View 开头算一次，内容区/侧栏共用，保证两边同一色调。
	atmoColor ui.Color
	atmoOn    bool

	// pal 是本帧的 Cloudy 调色板（系统亮/暗 + 封面 accent）。页面读
	// c.Theme()，Shell 的侧栏/标题栏/播放栏用 pal 拿 bg/sidebar/cardShade。
	pal palette
}

// NewShell 构造外壳。所有外部能力由 deps 注入；nil 依赖显示「未接入」。
// 它只做本地读取（音量、当前账号、队列当前项），不发网络请求。
func NewShell(deps ShellDeps) *Shell {
	if deps.Update == nil {
		deps.Update = func(fn func()) { fn() }
	}
	s := &Shell{
		deps:          deps,
		update:        deps.Update,
		page:          pageDiscover,
		player:        deps.Player,
		volume:        1,
		login:         loginClosed,
		topPick:       -1,
		newAlbumPick:  -1,
		artistDirSex:  -1,
		artistDirType: -1,
		searchStatus:  "输入歌名，回车或点「搜索歌曲」开始",
		covers:        newCoverCache(deps.FetchCover, deps.Update),
	}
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
	// 简繁转换：默认关闭；读取失败也按关闭。
	s.convertProfile = ""
	if deps.GetConvertProfile != nil {
		if p, err := deps.GetConvertProfile(); err == nil {
			s.convertProfile = normalizeConvertProfile(p)
		} else {
			log.Printf("ui: 读取简繁转换偏好失败: %v", err)
		}
	}
	s.convertPick = convertIndex(s.convertProfile)
	// 外观：跟随系统为缺省；accent 空串表示跟随封面/默认色。
	if deps.LoadAppearance != nil {
		theme, accent, err := deps.LoadAppearance()
		if err != nil {
			log.Printf("ui: 读取外观偏好失败: %v", err)
		} else {
			s.themeMode = normalizeThemeMode(theme)
			// Cloudy 宣传照是深色沉浸首页；首次运行（偏好为空）按深色，
			// 用户显式选过 light/system 则尊重其选择。
			if strings.TrimSpace(theme) == "" {
				s.themeMode = 2
			}
			s.accentHex = accent
			s.chosenAccent = parseAccent(accent)
		}
	}
	s.themePick = s.themeMode
	if deps.LoadSidebarWidth != nil {
		if w, err := deps.LoadSidebarWidth(); err == nil {
			s.sidebarWidth = clampSidebarWidth(float32(w))
		} else {
			log.Printf("ui: 读取侧栏宽度偏好失败: %v", err)
		}
	}
	// 关闭到托盘默认开启：读取失败也按开启显示，与实际关闭行为一致
	// （main.go 读不到偏好时同样按开启处理）。
	s.closeToTray = true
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
func (s *Shell) View(c *ui.Context) {
	// 帧内 panic 落成本地崩溃记录（脱敏、0600），随后原样重 panic 不吞掉。
	defer diag.RecoverFrame()
	// 每帧重建时挂上 Cloudy 主题：MyGo 每次构建前会把主题重置为系统
	// 外观，所以不能只在首次进入时设；dark 读的就是系统外观。
	s.pal = s.applyTheme(c)
	// 背景氛围跟当前播放封面走：每帧只查缓存（主色在封面解码时已算好）。
	s.atmoColor, s.atmoOn = s.coverAtmosphere()
	s.syncQueueCurrent()
	s.syncPlayMode()
	s.registerShortcuts(c)
	if s.lyricsOpen {
		s.ensureLyrics()
	}
	if s.page == pageDiscover {
		s.ensureDiscovery()
	}
	if s.page == pageLibrary {
		s.ensureLibrary()
	}
	if s.page == pageSearch {
		s.ensureSearch()
	}
	if s.page == pageRecent {
		s.ensureRecent()
		if s.recentTab == 1 {
			s.ensureCloudHistory()
		}
	}
	if s.page == pagePersonalFM {
		s.ensurePersonalFM()
	}
	if s.page == pageCloud {
		s.ensureCloud()
	}
	if s.page == pageArtists {
		s.ensureArtistDirectory()
	}
	if s.page == pageSongInfo {
		s.ensureSongInfo()
	}
	if s.page == pageSettings {
		s.ensureAccountSecurity()
	}

	// Cloudy 的壳：侧栏从窗口顶一直到脚，主区在右侧（标题栏 + 页面 +
	// 浮动播放栏）。这样顶部条只压在内容区上，不会横穿侧栏。
	ui.Row(c).Fill().Children(func() {
		s.sidebar(c)
		ui.Column(c).Fill().Grow(1).Children(func() {
			s.titleBar(c)
			ui.Box(c).Fill().Grow(1).Children(func() {
				s.contentArea(c)
				s.playerBar(c)
			})
		})
	})

	// Now Playing 全屏层压在主界面上，队列/歌词抽屉再压在它上面。
	s.nowPlayingView(c)
	if s.queueOpen {
		s.queueDrawer(c)
	}
	if s.lyricsOpen {
		s.lyricsPanel(c)
	}
	// 菜单压在页面/抽屉上，但在登录与歌单对话框之下；对话框打开时收起菜单。
	if s.menu.open && s.dialogActive() {
		s.menu.open = false
	}
	s.cloudyMenu(c)
	if s.loginOpen {
		s.loginOverlay(c)
	}
	// 歌单模态对话框（新建/重命名/删除/导入/排序）：无激活时为空操作。
	s.playlistDialogs(c)
	s.fontPicker(c)
	s.commandPalette(c)
	s.cloudyToasts(c)
}

// navigate 切页；发现/我的首次进入时异步加载，已加载的页面保留状态。
// 返回发现页时 discoveryStarted 已置位，不会重新拉取三个区块。
// 侧栏切页视为新的起点，返回栈一并清空。
func (s *Shell) navigate(p page) {
	s.back = nil
	s.forward = nil
	s.switchPage(p)
}

// switchPage 只切页与触发懒加载，不动返回栈：goBack 弹栈后用它，
// 免得把栈里还该保留的层级一起清掉。
func (s *Shell) switchPage(p page) {
	s.page = p
	s.notice = ""
	switch p {
	case pageDiscover:
		s.ensureDiscovery()
	case pageLibrary:
		s.ensureLibrary()
	case pageSearch:
		s.ensureSearch()
	case pageRecent:
		// 每次进入最近播放都重新读一次：别的页面播放后历史会增长。
		s.loadRecent()
		if s.recentTab == 1 {
			s.loadCloudHistory("", false)
		}
	case pageCloud:
		// 云盘首屏由 ensureCloud 按需加载（未登录时先给登录引导）。
		s.ensureCloud()
	case pageArtists:
		s.ensureArtistDirectory()
	case pageSettings:
		s.ensureAccountSecurity()
	case pagePlaylistTags:
		s.ensurePlaylistTags()
	case pageMV:
		s.loadMV()
	}
}

// navActive 报告侧栏项是否应高亮：歌单详情挂在「我的」下，
// 发现页的曲目详情挂在「发现」下。
func (s *Shell) navActive(p page) bool {
	if s.page == p {
		return true
	}
	switch p {
	case pageLibrary:
		return s.page == pagePlaylist
	case pageDiscover:
		return s.page == pageTracks
	case pageSearch:
		// 专辑/歌手详情多从搜索结果进入，挂在「搜索」下；
		// 从发现页进入时也保持这一归属，避免侧栏空高亮。
		return s.page == pageAlbum || s.page == pageArtist
	}
	return false
}

// sidebarWidthNow 是本帧侧栏宽度：折叠时 64，否则拖动值或默认 232。
func (s *Shell) sidebarWidthNow() float32 {
	if s.sidebarCollapsed {
		return 64
	}
	if s.sidebarWidth <= 0 {
		return 232
	}
	return s.sidebarWidth
}

// clampSidebarWidth 把拖动宽度收敛到 [200, 380]（Cloudy sidebar_size.go）。
func clampSidebarWidth(w float32) float32 {
	if w <= 0 {
		return 0
	}
	return min(380, max(200, w))
}

func (s *Shell) sidebar(c *ui.Context) {
	t := c.Theme()
	// 侧栏要在任意页都列出「我的歌单」，故登录后在首次渲染时预加载一次
	// （不必先进「我的」页）。libraryState 离开 idle 后不再重复触发。
	if s.loggedIn && s.deps.MyPlaylists != nil && s.libraryState == stateIdle {
		s.loadLibrary()
	}
	width := s.sidebarWidthNow()
	// 窄窗时给内容区留至少 600（Cloudy sidebar_size.go 的 pageMin）。
	if !s.sidebarCollapsed {
		winW, _ := c.Size()
		if winW > 0 {
			most := max(float32(200), min(float32(380), winW-600))
			width = min(width, most)
		}
	}
	sidebar := ui.Column(c).Width(width).FillHeight().Padding(14).Gap(6).
		Background(s.pal.sidebar).DragWindow()
	sidebar.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(0).Grow(1).Children(func() {
				if !s.sidebarCollapsed {
					ui.Text(c, "EchoMusic").FontSize(SectionSize).Bold()
					ui.Text(c, "酷狗音乐 · 自用").TextColor(t.TextMuted).FontSize(CaptionSize)
				}
			})
			label, ico := "折叠侧栏", iconBack
			if s.sidebarCollapsed {
				label, ico = "展开侧栏", iconForward
			}
			if iconButton(c, ico, label, label).Clicked() {
				s.sidebarCollapsed = !s.sidebarCollapsed
			}
		})
		// Cloudy 的全局搜索在侧栏顶部；提交后切到搜索页，沿用原来的
		// 搜索/历史/联想逻辑。
		field := ui.SearchField(c.Key("sidebarSearch"), &s.query).
			Label("全局搜索").Placeholder("搜索歌曲").FillWidth()
		if field.Submitted() {
			s.navigate(pageSearch)
			s.doSearch()
		}
		ui.Divider(c)

		// 导航区可滚动：加入「我的歌单」子列表后行数会变多，让滚动区吸收增长，
		// 底部登录/账号区固定不被挤出（上游 SidebarNavigation 同样是可滚动列表）。
		ui.Box(c).FillWidth().Grow(1).Clip().Children(func() {
			ui.Scroll(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().
				TrackScroll(&s.navScroll).Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					nav := []struct {
						p     page
						label string
					}{
						{pageDiscover, "发现"},
						{pageSearch, "搜索"},
						{pageArtists, "歌手分类"},
						{pagePersonalFM, "私人 FM"},
						{pageLibrary, "我的"},
						{pagePlaylistTags, "歌单分类"},
						{pageImportPlaylist, "导入歌单"},
						{pageMV, "MV"},
						{pageRecent, "最近播放"},
						{pageCloud, "云盘"},
						{pageSettings, "设置"},
					}
					for _, item := range nav {
						entry := item
						active := s.navActive(entry.p)
						btn := ui.ButtonBase(c).FillWidth().Height(36).Gap(10).Padding(0, 10).
							Radius(RadiusSmall).Label(entry.label)
						if active {
							btn = btn.Background(s.pal.hover)
						} else if btn.Hovered() {
							btn = btn.Background(s.pal.hover)
						}
						iconColor := t.TextMuted
						textColor := t.Text
						if active {
							iconColor = t.Accent
							textColor = t.Accent
						}
						btn = btn.Children(func() {
							ui.Icon(c, navIcon(entry.p)).Size(17, 17).TextColor(iconColor)
							ui.Text(c, entry.label).FontSize(13.5).FontWeight(500).TextColor(textColor)
							ui.Spacer(c).Grow(1)
						})
						if btn.Clicked() {
							s.navigate(entry.p)
						}
					}
					// 「我的歌单」子列表（登录后显示，点击直接进歌单详情）。
					s.sidebarPlaylists(c, t)
				})
			})
			// 有溢出时才出现上下边缘渐隐（Cloudy ui_main.go:518）。
			if s.navScroll.MaxY > 0 {
				top := scrollFadeAmount(s.navScroll.Y, 0, 16)
				bottom := scrollFadeAmount(s.navScroll.MaxY-s.navScroll.Y, 0, 16)
				if top > 0 {
					scrollEdge(c, s.pal.sidebar, false).Opacity(top)
				}
				if bottom > 0 {
					scrollEdge(c, s.pal.sidebar, true).Opacity(bottom)
				}
			}
		})

		ui.Divider(c)
		if s.loggedIn {
			name := s.nickname
			if name == "" {
				name = "已登录"
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Avatar(c, name, nil)
				ui.Column(c).Gap(2).Grow(1).Children(func() {
					ui.Text(c, name).FontSize(BodySize).MaxLines(1)
					ui.Text(c, "已登录").TextColor(t.TextMuted).FontSize(CaptionSize)
				})
				menuBtn := iconButton(c, iconChevronDown, "账号菜单", "账号菜单")
				if menuBtn.Clicked() {
					b := menuBtn.Bounds()
					s.openCloudyMenu(b.X, b.Y+b.H+4, []cloudyMenuItem{
						{Label: "账号资料", Icon: iconInfo, Do: func() { s.navigate(pageSettings) }},
						{Label: "退出登录", Icon: iconClose, Danger: true, Do: func() { s.logout() }},
					})
				}
			})
		} else {
			if primaryButton(c, "扫码登录").Clicked() {
				s.openLogin()
			}
			ui.Text(c, "未登录：可浏览发现页，歌单与每日推荐需登录").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}

		// Cloudy sidebarResizer：右缘 6px 可拖宽，双击复位。
		if !s.sidebarCollapsed {
			edge := ui.Box(c.Key("sidebar-edge")).Absolute().Right(0).Top(0).Bottom(0).Width(6).
				Cursor(ui.CursorResizeEW).Label("调整侧边栏宽度")
			if edge.DoubleClicked() {
				s.sidebarWidth = 0
				s.saveSidebarWidth()
				return
			}
			if dx, _, ok := edge.Dragged(); ok && dx != 0 {
				s.sidebarWidth = clampSidebarWidth(s.sidebarWidthNow() + dx)
				s.sideDragging = true
			} else if s.sideDragging {
				s.sideDragging = false
				s.saveSidebarWidth()
			}
			if edge.Hovered() {
				edge.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(ui.Rect{X: r.X + r.W/2 - 1, Y: r.Y, W: 2, H: r.H}, c.Theme().Accent.Alpha(0.5), 1)
				})
			}
		}
	})
}

// saveSidebarWidth 落盘拖宽结果；nil deps 时只在本次运行生效。
func (s *Shell) saveSidebarWidth() {
	save := s.deps.SaveSidebarWidth
	if save == nil {
		return
	}
	if err := save(int(s.sidebarWidth)); err != nil {
		log.Printf("ui: 保存侧栏宽度失败: %v", err)
	}
}

// sidebarPlaylists 在侧栏导航下方列出「我的歌单」子列表（对照上游
// SidebarPlaylistHeader + SidebarPlaylistRow）。仅在登录后显示；点击进歌单详情，
// 当前打开的歌单高亮。加载/失败/空各给一句提示，不占满侧栏。
func (s *Shell) sidebarPlaylists(c *ui.Context, t *ui.Theme) {
	if !s.loggedIn || s.deps.MyPlaylists == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		// 「我的歌单」标题行 + 刷新/导入/新建（对照上游 SidebarPlaylistHeader 的工具栏）。
		// 标签用「刷新歌单 / 导入外部歌单 / 新建空歌单」，避免与「我的」页的同名按钮冲突。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(2).Children(func() {
			ui.Text(c, "我的歌单").TextColor(t.TextMuted).FontSize(CaptionSize).Bold().Grow(1)
			if iconButton(c, iconRefresh, "刷新歌单", "刷新歌单").Clicked() {
				s.loadLibrary()
			}
			if iconButton(c, iconImport, "导入外部歌单", "导入外部歌单").Clicked() {
				s.importDialogOpen = true
			}
			if iconButton(c, iconPlus, "新建空歌单", "新建空歌单").Clicked() {
				s.beginCreatePlaylist()
			}
		})
		switch s.libraryState {
		case stateLoading:
			ui.Text(c, "加载中…").TextColor(t.TextMuted).FontSize(CaptionSize).Padding(0, 8)
			return
		case stateError:
			ui.Text(c, "歌单加载失败").TextColor(t.TextMuted).FontSize(CaptionSize).Padding(0, 8)
			return
		case stateUnavailable:
			return
		}
		if len(s.playlists) == 0 {
			ui.Text(c, "暂无歌单").TextColor(t.TextMuted).FontSize(CaptionSize).Padding(0, 8)
			return
		}
		for i := range s.playlists {
			row := s.playlists[i]
			active := s.page == pagePlaylist && s.detailRow.CloudListID == row.CloudListID
			btn := ui.ButtonBase(c).FillWidth().Height(24).Padding(0, 8).
				Radius(ControlRadius).Label(row.Title)
			if active {
				btn = btn.Background(selectedTone(t.Accent))
			} else if btn.Hovered() {
				btn = btn.Background(t.Surface)
			}
			textColor := t.Text
			if active {
				textColor = t.AccentText
			}
			btn = btn.Children(func() {
				ui.Icon(c, iconLibrary).Size(13, 13).TextColor(t.TextMuted)
				ui.Text(c, row.Title).FontSize(CaptionSize).TextColor(textColor).MaxLines(1)
				ui.Spacer(c).Grow(1)
			})
			if btn.Clicked() {
				s.openPlaylist(row)
			}
		}
	})
}

func (s *Shell) contentArea(c *ui.Context) {
	// 内容区是浮在 shell 底上的主面板：上游 main #29292b + cardRadius 10，
	// 左右留白 32（Theme.qml:92/99）。
	// Cloudy 的主区是平铺的页面底色；播放栏浮在底部，所以内容给
	// 84+12 的底部留白，滚动内容可以从它下面经过。
	panel := ui.Box(c).Fill().Grow(1).Background(s.pal.bg)
	panel.Padding(20, PageInset, 84+12, PageInset).Gap(10).Children(func() {
		switch s.page {
		case pageDiscover:
			s.discoveryPage(c)
		case pageSearch:
			s.searchPage(c)
		case pageLibrary:
			s.libraryPage(c)
		case pagePlaylist:
			s.playlistPage(c)
		case pageTracks:
			s.tracksPage(c)
		case pageRecent:
			s.recentPage(c)
		case pageAlbum:
			s.albumPage(c)
		case pageArtist:
			s.artistPage(c)
		case pageSettings:
			s.settingsPage(c)
		case pagePersonalFM:
			s.personalFMPage(c)
		case pageCloud:
			s.cloudPage(c)
		case pageArtists:
			s.artistDirectoryPage(c)
		case pageSongInfo:
			s.songInfoPage(c)
		case pagePlaylistTags:
			s.playlistTagsPage(c)
		case pageImportPlaylist:
			s.importPlaylistPage(c)
		case pageMV:
			s.mvPage(c)
		}
	})
}

// refresh 在 UI 线程之外的状态变更后请求重绘。
func (s *Shell) refresh() { s.update(func() {}) }

// ensureDiscovery 只在第一次进入发现页时触发加载。
func (s *Shell) ensureDiscovery() {
	if s.discoveryStarted {
		return
	}
	s.discoveryStarted = true
	s.reloadDiscovery()
}

// reloadDiscovery 并发刷新榜单/每日推荐/推荐歌单/新歌/新碟/为你推荐/风格推荐/编辑精选，
// 各自带请求代号。八个区块互相独立：任一失败只影响自己，不影响其它区块的加载与显示。
func (s *Shell) reloadDiscovery() {
	s.loadRanks()
	s.loadDaily()
	s.loadTopPlaylists()
	s.loadNewSongs()
	s.loadNewAlbums()
	s.loadHomeRecommendations()
	// 刷新沿用当前标签选择（上游 retry(Style) 同样带回 m_selectedTags）；
	// 首次进入时列表为空，请求的就是服务端默认推荐。
	s.loadStyleRecommendations(s.styleTagIDs())
	s.loadEditorPlaylists()
}

func (s *Shell) ensureLibrary() {
	if s.libraryState == stateIdle {
		s.loadLibrary()
	}
	s.ensureAccount()
	s.ensureAsset()
}

// --- 小工具 ---

func clampUnit(v float64) float64 {
	switch {
	case v != v: // NaN
		return 1
	case v < 0:
		return 0
	case v > 1:
		return 1
	default:
		return v
	}
}

func artistsOf(s domain.SearchSong) string {
	names := make([]string, 0, len(s.Artists))
	for _, a := range s.Artists {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	if len(names) == 0 {
		return "未知歌手"
	}
	return strings.Join(names, "、")
}

func songTitle(s domain.SearchSong) string {
	if strings.TrimSpace(s.Title) == "" {
		return "未知曲目"
	}
	return s.Title
}

func songsOf(rows []SearchRow) []domain.SearchSong {
	out := make([]domain.SearchSong, len(rows))
	for i := range rows {
		out[i] = rows[i].Song
	}
	return out
}

// stateMessage 把三态变成一句话：空态写原因+下一步，错误只给简要原因。
func stateMessage(st searchState, errText, emptyText string) (string, bool) {
	switch st {
	case stateLoading:
		return "加载中…", true
	case stateError:
		return "加载失败：" + errText + "。可点「刷新」重试", true
	case stateEmpty:
		return emptyText, true
	case stateUnavailable:
		return errText + "；接线后会显示内容", true
	case stateIdle:
		return "尚未加载。可点「刷新」开始", true
	default:
		return "", false
	}
}

// currentSongID 返回队列当前曲目的 ID，用于列表高亮；空队列返回 ""。
func (s *Shell) currentSongID() string {
	if s.queue == nil {
		return ""
	}
	song, ok := s.queue.Current()
	if !ok {
		return ""
	}
	return song.ID
}

func (s *Shell) isPlayingID(id string) bool {
	return id != "" && id == s.currentSongID()
}

// rowBackground 给当前播放项一个高亮底色。
// rowBackground 给当前播放行一层 accent × 0.12 的淡色（ThemeColors.qml:28）。
func rowBackground(t *ui.Theme, playing bool) ui.Color {
	if playing {
		return selectedTone(t.Accent)
	}
	return ui.Transparent
}

// rowHoverBackground 在播放高亮之外补一层 hover 反馈（列表行的 hover 态）。
func rowHoverBackground(t *ui.Theme, playing, hovered bool) ui.Color {
	if playing {
		return selectedTone(t.Accent)
	}
	if hovered {
		return t.Surface
	}
	return ui.Transparent
}

// syncQueueCurrent 让播放栏跟随队列当前项。自动续播/外部改队列时，
// 队列回调只触发重绘，标题与高亮在这里对齐。
func (s *Shell) syncQueueCurrent() {
	if s.queue == nil {
		return
	}
	// 云盘播放不经过队列：若此刻正在放云盘曲目，别用队列里的旧曲覆盖它。
	if s.cloudPlaying {
		return
	}
	song, ok := s.queue.Current()
	if !ok || song.ID == "" || song.ID == s.nowPlaying.ID {
		return
	}
	s.nowPlaying = song
	s.hasPlaying = true
	s.playErr = ""
	s.ensureLyrics()
}

// syncPlayMode 让界面副本跟随队列上的模式（main.go/托盘等外部改动后）。
func (s *Shell) syncPlayMode() {
	if s.queue == nil {
		return
	}
	s.playMode = NormalizePlayMode(s.queue.Mode())
}

// currentPlayMode 返回队列上的模式，队列未接入时按顺序播放。
func (s *Shell) currentPlayMode() string {
	if s.queue == nil {
		return PlayModeSequence
	}
	return NormalizePlayMode(s.queue.Mode())
}

// playRows 把一组歌曲设为队列并从第 i 首开始播放。
func (s *Shell) playRows(rows []SearchRow, i int) {
	if i < 0 || i >= len(rows) || s.queue == nil {
		return
	}
	s.queue.Replace(songsOf(rows))
	s.queue.SetIndex(i)
	s.playSong(rows[i].Song)
}

// playSong 立即更新「正在播放」状态，再异步取址/打开/播放。
func (s *Shell) playSong(song domain.SearchSong) {
	s.cloudPlaying = false // 回到普通播放：队列同步恢复接管 nowPlaying
	gen := s.beginPlay(song)
	s.ensureLyrics()
	s.refresh()
	if s.deps.Play == nil {
		s.applyPlay(gen, fmt.Errorf("未接入播放服务"))
		return
	}
	play := s.deps.Play
	go func() {
		err := play(context.Background(), song)
		s.update(func() { s.applyPlay(gen, err) })
		if err == nil {
			s.preloadNext()
		}
	}()
}

// beginPlay 只改状态，返回本次播放的代号；测试直接调用它，不起 goroutine。
func (s *Shell) beginPlay(song domain.SearchSong) uint64 {
	s.playGen++
	s.nowPlaying = song
	s.hasPlaying = true
	s.playErr = ""
	return s.playGen
}

func (s *Shell) applyPlay(gen uint64, err error) {
	if gen != s.playGen {
		return
	}
	if err != nil {
		log.Printf("ui: 播放失败: %v", err)
		s.playErr = "播放失败：" + briefReason(err) + "。可换一首或检查网络"
		s.refresh()
	}
}

// preloadNext 在后台预取队列的下一首；失败只记日志。
// 随机模式的下一首要消费随机状态才能确定，预取会打乱「已播集合」，
// 因此跳过（少一次预取，不影响正确性）。
func (s *Shell) preloadNext() {
	preload := s.deps.Preload
	if preload == nil || s.queue == nil {
		return
	}
	next, ok := s.peekNext()
	if !ok {
		return
	}
	go func() {
		if err := preload(context.Background(), next); err != nil {
			log.Printf("ui: 预取下一首失败: %v", err)
		}
	}()
}

// peekNext 按播放模式预测下一首，不改队列状态。
func (s *Shell) peekNext() (domain.SearchSong, bool) {
	items := s.queue.Items()
	idx := s.queue.Index()
	if idx < 0 || idx >= len(items) {
		return domain.SearchSong{}, false
	}
	switch NormalizePlayMode(s.queue.Mode()) {
	case PlayModeSequence:
		if idx+1 >= len(items) {
			return domain.SearchSong{}, false
		}
		return items[idx+1], true
	case PlayModeLoop:
		return items[(idx+1)%len(items)], true
	case PlayModeSingle:
		return items[idx], true
	default: // shuffle：见 preloadNext 的说明
		return domain.SearchSong{}, false
	}
}

// selectNext 前进一首，边界行为由队列的播放模式决定。
func (s *Shell) selectNext() (domain.SearchSong, bool) {
	if s.queue == nil {
		return domain.SearchSong{}, false
	}
	return s.queue.Next()
}

// selectPrev 后退一首，边界行为由队列的播放模式决定。
func (s *Shell) selectPrev() (domain.SearchSong, bool) {
	if s.queue == nil {
		return domain.SearchSong{}, false
	}
	return s.queue.Prev()
}

// togglePlay 播放/暂停切换；空队列时先尝试播当前项。
func (s *Shell) togglePlay() {
	if s.player == nil {
		s.playErr = "未接入播放器"
		return
	}
	if s.player.Playing() {
		s.player.Pause()
		return
	}
	if !s.hasPlaying {
		if s.queue != nil {
			if song, ok := s.queue.Current(); ok {
				s.playSong(song)
				return
			}
		}
		s.playErr = "队列为空：先搜索或打开歌单"
		return
	}
	s.player.Play()
}

// prevSong / nextSong 是播放栏按钮的动作。
func (s *Shell) prevSong() {
	song, ok := s.selectPrev()
	if !ok {
		s.playErr = "已经是第一首"
		return
	}
	s.playSong(song)
}

func (s *Shell) nextSong() {
	song, ok := s.selectNext()
	if !ok {
		s.playErr = "已经是最后一首"
		return
	}
	s.playSong(song)
}

// jumpQueue 跳到队列第 i 首并播放（队列抽屉点击）。
func (s *Shell) jumpQueue(i int) {
	if s.queue == nil || !s.queue.SetIndex(i) {
		return
	}
	song, ok := s.queue.Current()
	if !ok {
		return
	}
	s.playSong(song)
}

// cyclePlayMode 循环切换播放模式（顺序 → 列表循环 → 单曲循环 → 随机），
// 写到队列上并持久化。保存失败只提示，模式仍然生效。
func (s *Shell) cyclePlayMode() {
	if s.queue == nil {
		return
	}
	next := NextPlayMode(s.queue.Mode())
	s.queue.SetMode(next)
	s.playMode = next
	save := s.deps.SavePlayMode
	if save == nil {
		s.notice = "未接入设置服务：播放模式只在本次运行生效"
		s.refresh()
		return
	}
	if err := save(next); err != nil {
		log.Printf("ui: 保存播放模式失败: %v", err)
		s.notice = "保存播放模式失败：" + briefReason(err) + "。本次运行仍按「" +
			playModeLabel(next) + "」播放"
		s.refresh()
		return
	}
	s.notice = "已切换播放模式：「" + playModeLabel(next) + "」"
	s.refresh()
}

// coverElem 按 URL 显示封面；shape 取封面语义圆角（CoverMedia 6 /
// CoverCard 10 / CoverCircle w/2），不再由调用点各传数字。
// 缓存未命中时起一次异步下载，失败/无 URL 显示占位。
// 占位对齐上游 EchoCover.qml:31-33,57：hover 面色 + 半边长音符 + 0.3 不透明度。
func (s *Shell) coverElem(c *ui.Context, url string, w, h float32, shape CoverShape) ui.Element {
	t := c.Theme()
	radius := shape.radius(min32(w, h))
	if bm := s.covers.get(url); bm != nil {
		return ui.Image(c, bm).Width(w).Height(h).Fit(ui.Cover).Radius(radius)
	}
	if url != "" {
		s.covers.request(url)
	}
	return ui.Box(c).Width(w).Height(h).Background(t.SurfaceHover).Radius(radius).
		Center().Children(func() {
		ui.Text(c, "♪").FontSize(min32(w, h) * 0.5).TextColor(t.Text).Opacity(0.3)
	})
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
