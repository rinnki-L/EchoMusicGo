package ui

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
	"probe/internal/diag"
)

// shellSearch 收纳 Shell 中「搜索」领域的字段（匿名嵌入，s.field 访问不变）。
type shellSearch struct {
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

	// 搜索页结果页签：searchTab 是当前选中（0 歌曲 … 6 用户）。各非歌曲页签
	// 各有一份独立分页状态（searchTab[T]），切换页签 / 改关键词互不串结果。
	// 用户页签没有上游端点，userSearch 只承载「暂不支持」状态。
	searchTab      int
	albumSearch    searchTab[domain.AlbumSummary]
	artistSearch   searchTab[domain.ArtistSummary]
	playlistSearch searchTab[domain.PlaylistSummary]
	lyricSearch    searchTab[domain.LyricHit]
	mvSearch       searchTab[domain.MvSummary]
	userSearch     searchTab[struct{}]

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
	// 搜索页联想列表的键盘高亮：suggestNav 为假时没有高亮（Enter 直接搜索
	// 输入内容），为真时 suggestHighlight 是当前项下标；suggestClosed 记录
	// Esc 已把列表收起（直到输入再次变化）。
	suggestNav       bool
	suggestHighlight int
	suggestClosed    bool
	suggestList      ui.ListState
}

// shellDiscovery 收纳 Shell 中「发现」领域的字段（匿名嵌入，s.field 访问不变）。
type shellDiscovery struct {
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
	// 每日推荐历史日期目录与「追加 30」的状态（everyday_history / everyday_more）。
	dailyDays       []DailyHistoryDay
	dailyDayLabel   string // 当前查看的日期文案；空串=今天
	dailyHistoryGen uint64
	dailyMoreState  searchState
	dailyMoreErr    string
	dailyMoreGen    uint64

	topCards []playlistcard.PlaylistCard
	topState searchState
	topErr   string
	topGen   uint64
	topGrid  ui.GridState
	topPick  int

	// --- 首页台历 deck（Cloudy ui_deck.go）+ 榜单试听 ---
	// deck 是首页台历的翻页状态；deckHints 记录本次运行已经自动提示过
	// 几次翻页（不落盘，Cloudy 落盘的是 DeckHints）。
	deck      homeDeckState
	deckHints int
	// 榜单前 3 首试听（rank_audio）：按 rank id 缓存，rankPreviewFor 记录
	// 已经为哪一代榜单拉过，避免每帧重复请求。
	rankPreview      map[uint64][]SearchRow
	rankPreviewState map[uint64]searchState
	rankPreviewErr   map[uint64]string
	rankPreviewGen   uint64
	rankPreviewFor   uint64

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
}

// shellLibrary 收纳 Shell 中「我的歌单」领域的字段（匿名嵌入，s.field 访问不变）。
type shellLibrary struct {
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
	// --- 歌单库排序（playlist_sort）---
	librarySortMode bool
	librarySortBusy bool
}

// shellDetail 收纳 Shell 中「歌单详情」领域的字段（匿名嵌入，s.field 访问不变）。
type shellDetail struct {
	// --- 歌单详情 ---
	detailRow    PlaylistRow
	detailTracks []SearchRow
	detailFiles  []uint64 // 与 detailTracks 对齐的 file_id；nil 表示未知（只读）
	// detailBase 是云端顺序的原始读取结果（detailTracks/files/collectedAt 由
	// 它按 detailSort 派生），切回「默认顺序」时靠它还原。
	detailBase []PlaylistTrackRow
	// detailSort 是详情页当前排序（detailSortDefault / Collected / Title /
	// Artist）。排序是纯视图重排，不写回云端。
	detailSort  int
	detailState searchState
	detailErr   string
	detailGen   uint64
	detailList  ui.ListState
	// detailRevision 来自曲目读取的 list_ver，供排序乐观锁；0 时回落 detailRow.Revision。
	detailRevision uint64
	// detailBusy 表示一次写操作（改名/删除/移出/排序）正在进行，禁用按钮防重复提交。
	detailBusy bool
	// detailRenaming / detailDeleteConfirm 是重命名输入、删除二次确认的界面态。
	detailRenaming      bool
	detailRenameInput   string
	detailDeleteConfirm bool
}

// shellSelection 收纳 Shell 中「歌曲列表多选 / 批量操作」领域的字段
// （匿名嵌入，s.field 访问不变）。选择按当前列表下标记录，换页/重载时清空。
type shellSelection struct {
	active bool
	scope  selectionScope
	chosen map[int]struct{}
	busy   bool
	err    string
	dialog selectionDialog
	// targetPlaylist 是「加入歌单」弹窗里当前选中的自建歌单。
	targetPlaylist uint64
}

// shellTags 收纳 Shell 中「歌单分类标签（playlist_tags）」领域的字段（匿名嵌入，s.field 访问不变）。
type shellTags struct {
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
}

// shellImport 收纳 Shell 中「导入歌单（import_playlist）」领域的字段（匿名嵌入，s.field 访问不变）。
type shellImport struct {
	// --- 导入歌单（import_playlist）---
	importURL        string
	importState      searchState
	importErr        string
	importTask       *ImportTaskRow
	importStatusRows []ImportTaskRow
	importStatusErr  string
	importBusy       bool
}

// shellTasks 收纳 Shell 中「任务中心」领域的字段（匿名嵌入，s.field 访问不变）。
type shellTasks struct {
	// taskImportURL 是任务中心顶部「从分享链接发起歌单导入」输入框的内容。
	taskImportURL string
}

// shellTracks 收纳 Shell 中「曲目详情（榜单 / 推荐歌单 / 搜索结果）」领域的字段（匿名嵌入，s.field 访问不变）。
type shellTracks struct {
	// --- 曲目详情（榜单 / 推荐歌单 / 搜索结果）---
	// tracksKind 是 "榜单" / "歌单"，只用于空态文案。
	tracksKind string
	// tracksCover 是来源榜单/歌单的封面，用于详情页头（可为空）。
	tracksCover string
	// tracksFrom 是打开曲目详情的来源页，只用于侧栏高亮（返回走返回栈）。
	tracksFrom     page
	tracksTitle    string
	tracksSubtitle string
	tracksRows     []SearchRow
	tracksState    searchState
	tracksErr      string
	tracksGen      uint64
	tracksList     ui.ListState
}

// shellRecent 收纳 Shell 中「最近播放」领域的字段（匿名嵌入，s.field 访问不变）。
type shellRecent struct {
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
}

// shellStats 收纳 Shell 中「听歌统计」领域的字段（匿名嵌入，s.field 访问不变）。
type shellStats struct {
	// --- 听歌统计 ---
	statsData  *StatsOverview
	statsState searchState
	statsErr   string
	statsGen   uint64
	// statsTab 是窗口页签：0 = 本周，1 = 全部。
	statsTab int
	// statsBusy 表示正在生成/保存分享图片，避免重复点导出。
	statsBusy bool
}

// shellFavorites 收纳 Shell 中「我喜爱的音乐」领域的字段（匿名嵌入，s.field 访问不变）。
type shellFavorites struct {
	// --- 我喜爱的音乐（默认收藏歌单）---
	favTracks []SearchRow
	favState  searchState
	favErr    string
	favGen    uint64
	favList   ui.ListState
	// favTab 是页签：0 歌曲 / 1 歌手 / 2 用户 / 3 专辑 / 4 视频。
	favTab int
	// 关注歌手/用户（user_follow 拆分）。
	favSingers     []FollowUserRow
	favUsers       []FollowUserRow
	favFollowState searchState
	favFollowErr   string
	favFollowGen   uint64
	// 收藏视频（user_video_collect）。
	favVideos     []FavoriteVideoRow
	favVideoState searchState
	favVideoErr   string
	favVideoGen   uint64
	favVideoPage  uint32
	favVideoTotal *uint64
	favVideoMore  bool
}

// shellAccount 收纳 Shell 中「「我的」账号资料（user_detail + user_info + user_vip_detail）」领域的字段（匿名嵌入，s.field 访问不变）。
type shellAccount struct {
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
}

// shellArtistDir 收纳 Shell 中「歌手分类目录（artist_lists）」领域的字段（匿名嵌入，s.field 访问不变）。
type shellArtistDir struct {
	// --- 歌手分类目录（artist_lists）---
	artistDir      *ArtistDirectoryPage
	artistDirState searchState
	artistDirErr   string
	artistDirGen   uint64
	artistDirSex   int // SexFilters 下标
	artistDirType  int // TypeFilters 下标
	artistDirList  ui.ListState
}

// shellSongInfo 收纳 Shell 中「歌曲资料（krm_audio + song_ranking）」领域的字段（匿名嵌入，s.field 访问不变）。
type shellSongInfo struct {
	// --- 歌曲资料（krm_audio + song_ranking）---
	songInfo       *SongInfo
	songInfoState  searchState
	songInfoErr    string
	songInfoGen    uint64
	songInfoSongID uint64
	// songInfoSong 是资料页当前目标歌曲（openSongInfo 写入）；资料/长尾/分享/标题
	// 回退都跟着它，而不是 nowPlaying（详情可以从任意歌曲行打开）。
	songInfoSong domain.SearchSong

	// --- 评论（B4，挂在歌曲资料页 / MV 详情页）---
	comments           []CommentRow
	commentsResourceID string
	// commentResource 是当前评论资源类型（music 等），commentTargetID 是资源 id，
	// commentHash 是当前歌曲 hash（comment_music_main 的 extdata）。
	// 歌曲资料页用当前曲目 MixSongID；MV 详情页用其关联歌曲的 album_audio_id。
	commentResource    string
	commentTargetID    uint64
	commentHash        string
	commentState       searchState
	commentErr         string
	commentGen         uint64
	commentWriteGen    uint64
	commentTotal       uint64
	commentPage        uint32
	commentHasMore     bool
	commentLoadingMore bool
	commentInput       string
	commentBusy        bool
	commentAttach      []CommentImage
	commentAttachBusy  bool
	commentAttachGen   uint64
	commentReplyActive bool
	commentReplyTarget CommentRow
	commentReplyInput  string
	commentDeleteID    string // 非空表示等待二次确认删除该评论
}

// shellNav 收纳 Shell 中「返回 / 前进栈（详情页互跳；标题栏按钮驱动）」领域的字段（匿名嵌入，s.field 访问不变）。
type shellNav struct {
	// --- 返回 / 前进栈（详情页互跳；标题栏按钮驱动）---
	back    []navTarget
	forward []navTarget

	// winMaximized 是窗口最大化状态的界面副本：由 main.go 的
	// OnMaximize/OnUnmaximize 经 SetWindowMaximized 更新，只用于切图标。
	winMaximized bool
}

// shellFM 收纳 Shell 中「私人 FM」领域的字段（匿名嵌入，s.field 访问不变）。
type shellFM struct {
	// --- 私人 FM ---
	fmTracks []FMTrack
	fmIndex  int
	fmState  searchState
	fmErr    string
	fmGen    uint64
}

// shellCloud 收纳 Shell 中「云盘」领域的字段（匿名嵌入，s.field 访问不变）。
type shellCloud struct {
	// --- 云盘 ---
	cloudRows          pagedRows[CloudTrack]
	cloudGen           uint64
	cloudQuota         CloudQuota
	cloudPlaying       bool   // 当前播放是否来自云盘（阻止队列同步覆盖 nowPlaying）
	cloudDeleteConfirm uint64 // 待二次确认删除的 file_id（0 表示无）
	cloudBusy          bool   // 删除进行中
	cloudUpload        shellCloudUpload
}

// shellAlbum 收纳 Shell 中「专辑详情」领域的字段（匿名嵌入，s.field 访问不变）。
type shellAlbum struct {
	// --- 专辑详情 ---
	albumID        uint64
	albumTitle     string
	albumInfo      *AlbumInfo
	albumInfoState searchState
	albumInfoErr   string
	albumGen       uint64
	albumSongs     pagedRows[SearchRow]
	albumSongGen   uint64
}

// shellArtist 收纳 Shell 中「歌手详情」领域的字段（匿名嵌入，s.field 访问不变）。
type shellArtist struct {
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
}

// shellQueue 收纳 Shell 中「队列抽屉 / 歌词」领域的字段（匿名嵌入，s.field 访问不变）。
type shellQueue struct {
	// --- 队列抽屉 / 歌词 ---
	queueOpen  bool
	queueList  ui.ListState
	lyricsOpen bool
	// --- 待播清单的「添加歌单」与空队列歌单 ---
	// queueAdding 是「添加歌单到播放列表」抽屉的开关。
	queueAdding bool
	// queueLists 是我自己的歌单（含喜欢），供抽屉与空队列列表使用。
	queueLists      []PlaylistRow
	queueListsState searchState
	queueListsErr   string
	queueListsGen   uint64
	// queuePlaylistID 是正在载入的歌单 ID（0 表示空闲），用来禁用重复点击。
	queuePlaylistID uint64
	lyricDoc        *LyricDoc
	lyricsState     searchState
	lyricsErr       string
	lyricsGen       uint64
	lyricsSongID    string
	// 歌词偏移（毫秒）：lyricDocRaw 是未叠加偏移的原始文档，lyricDoc 是叠加
	// 偏移后的视图，显示与选行都读 lyricDoc。
	lyricOffset int64
	lyricDocRaw *LyricDoc
	// 歌词来源弹层：候选列表 + 预览 + 选中下标（-1 表示无选中）。
	lyricSourceOpen   bool
	lyricCands        []LyricCandidate
	lyricCandState    searchState
	lyricCandErr      string
	lyricCandGen      uint64
	lyricSel          int
	lyricPreview      *LyricDoc
	lyricPreviewState searchState
	lyricPreviewErr   string
	lyricPreviewGen   uint64
	// 复制歌词的 Shift 连选区间：anchor/end 是行下标，-1 表示无选择。
	lyricSelAnchor int
	lyricSelEnd    int
}

// shellNowPlaying 收纳 Shell 中「Now Playing 全屏层：npBackground 取八景之一，npTab 为五个页签之一，」领域的字段（匿名嵌入，s.field 访问不变）。
type shellNowPlaying struct {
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
	// 播放页皮肤：npSkin 决定「歌词」页签的整体排版
	// （classic/cover/photoWall/ktv/miro/claddagh/cadenza/cappella/fume/pendolo/diorama），npSkinPick 是设置页下拉的当前下标；
	// npPhotoWall 是照片墙皮肤的手势/漂移状态，npMiro 是米偌排版缓存，
	// npCladdagh 是回环皮肤的旋转与文本测量缓存，npCadenza 是心象皮肤的文本测量/落点缓存，
	// npCappella 是群唱皮肤的布局缓存与当前句动画状态，npFume 是浮名文章布局/镜头缓存，
	// npPendolo 是时计皮肤的机芯/歌词布局缓存，npDiorama 是镜台皮肤的粒子/画布/文本测量缓存。
	npSkin      string
	npSkinPick  int
	npPhotoWall photoWallState
	npMiro      miroState
	npCladdagh  claddaghState
	npCadenza   cadenzaState
	npCappella  cappellaState
	npFume      fumeState
	npPendolo   pendoloState
	npDiorama   dioDioramaState
	// 可选视频资源（动态封面 / KTV 背景）与 KTV 歌词滚动。
	npCoverVideo npVideoState
	npKtvVideo   npVideoState
	npKtvScroll  ui.ScrollState
	// 待播清单列表状态（与播放栏队列抽屉分开，避免同一帧两个 List 共用状态）。
	npQueueList ui.ListState
	// 歌词页右列滚动与当前行。
	npLyricScroll ui.ScrollState
	npLyricAt     int
	// 歌词自动跟随的暂停：手动滚动后 npLyricFollowHold 内不抢回当前行。
	npLyricSeen float32
	npLyricHold time.Time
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
}

// shellSettings 收纳 Shell 中「设置」领域的字段（匿名嵌入，s.field 访问不变）。
type shellSettings struct {
	// --- 设置 ---
	quality     string
	qualityPick int
	// 快捷键录制：正在录制的动作与列（窗口/全局）；shortcutNone 表示空闲。
	shortcutRecording       shortcutAction
	shortcutRecordingGlobal bool
	// 全局快捷键：启用开关与「动作→MyGo 加速器」。
	globalShortcutsEnabled bool
	globalShortcuts        map[string]string
	// 外观：themeMode 0=跟随系统 1=亮 2=暗；accentHex 空串=网易云红，
	// cover=跟随封面，system=跟随桌面，其余为 #RRGGBB。
	themeMode int
	themePick int
	accentHex string
	// 自定义主题色的取色对话框。
	accentOpen  bool
	accentDraft ui.Color
	accentDirty bool
	// 主题中心：自定义背景路径与解码后的位图；加载失败只影响背景本身。
	// themeBgAttemptedPath 记录已经尝试过的坏路径，避免每帧重复解码刷日志；
	// 只有显式「重试」或清除后才会再次尝试同一路径。
	themeBgPath          string
	themeBg              *ui.Bitmap
	themeBgLoadedPath    string
	themeBgAttemptedPath string
	themeBgLoading       bool
	themeBgErr           string
	themeBgGen           uint64
	// 界面语言 zh/en（空串按 zh）；languagePick 是设置页分段下标。
	language     string
	languagePick int
	// glassOff 关闭液态玻璃（Cloudy 的 settings.opaque），面板改用实色。
	glassOff bool
	// glassOpacity 是液态玻璃透明度 0..100（0=实色，越大越透）。
	glassOpacity int
	// motionLevel 动效档位：0=完整 1=简洁 2=关闭（Cloudy docs/ui.md）。
	motionLevel int
	// 字体族（空串=跟随系统）与字体选择对话框。
	fontFamily string
	fontOpen   bool
	// desktopLyricSize 是桌面歌词主行字号（0=默认 30）；另外三项是浮窗的
	// 下一行预览、加粗与对齐（0 居中 / 1 左 / 2 右）。
	desktopLyricSize       int
	desktopLyricNextLine   bool
	desktopLyricNextAlways bool
	desktopLyricBold       bool
	desktopLyricAlign      int
	// desktopLyricLook 是浮窗背景样式（glass/light/outline/color/plain）。
	desktopLyricLook string
	// desktopLyricToolsUnder 是工具胶囊当前在歌词下方（false=上方）；按窗口
	// 在屏幕上下半区切换，跨中线 24px 才换边，避免拖动时来回跳。
	desktopLyricToolsUnder bool
	// desktopLyricMore 是「更多」弹层是否展开。
	desktopLyricMore bool
	// 交替对齐的换行过渡：AltIdx 是上一帧行号，AltFrom 是换行前行号，
	// AltAt 是过渡起点（零值表示不播）。
	desktopLyricAltIdx  int
	desktopLyricAltFrom int
	desktopLyricAltAt   time.Time
	// 锁定后只让锁定按钮原位的小锁接收鼠标；Bounds 由工具条每帧回报。
	desktopLyricLockBounds ui.Rect
	desktopLyricInputSet   bool
	desktopLyricInputRect  ui.Rect
	// desktopLyricInputAt 是上次真正重申小锁窗位置/置顶的时间：矩形与显隐未变
	// 时不再每帧重申，只按固定间隔兜底重申一次（防被下层窗口盖住/被销毁）。
	desktopLyricInputAt time.Time
	// desktopLyricWidths 缓存交替滑移动画期间各行测量宽度，换行时只测一次。
	desktopLyricWidths    desktopLyricWidthCache
	desktopLyricWidth     int
	desktopLyricHeight    int
	desktopLyricResizing  bool
	desktopLyricResizeDir int
	desktopLyricLocked    bool
	// desktopLyricReset 置位后由浮窗自己的视图下一帧执行「重置尺寸」。
	desktopLyricReset bool
	// desktopLyricLockNotice 是锁定后胶囊提示的截止时间；零值表示不显示。
	desktopLyricLockNotice time.Time
	// lyricSkin 是歌词皮肤 key（cover/mono/gold/teal/rose）；
	// lyricSkinPick 是设置页分段控件下标。
	lyricSkin     string
	lyricSkinPick int
	// lyricConvert 是歌词简繁转换档位（""/t2s/s2t/s2tw/s2hk）；
	// lyricConvertPick 是设置页分段控件下标。
	lyricConvert     string
	lyricConvertPick int
	// lyricSnap 让拖动进度条吸附到最近一句歌词句首（默认开）。
	lyricSnap bool
	// 播放行为：启动恢复上次播放（默认开）/ 切歌淡入淡出（默认关）。
	playbackResume bool
	playbackFade   bool
	// 淡变时长（毫秒）与曲线下标（0 等功率 / 1 线性），默认 2000ms、等功率。
	fadeDurMS    int
	fadeCurveIdx int
	// 音量归一化：开关、基准 LUFS、最大增益 dB，默认 -18 / 12。
	normEnabled bool
	normTarget  float64
	normMaxGain float64
	// 均衡器：界面状态、拖动待存标记与「当前正在拖的滑杆」（-1 空闲，
	// 0..9 是频段，EQBandCount 是前级）。滑杆松手才落盘，避免拖动中频繁写盘。
	eq       EQState
	eqDirty  bool
	eqSlider int
	// eqHeld 记录各滑杆是否仍被指针按住（MyGo Slider 的 Dragging() 恒 false，
	// 用 HandleInput 自行跟踪按下/松开）。索引同 eqSlider。
	eqHeld [EQBandCount + 1]bool
}

// shellSidebar 收纳 Shell 中「侧栏：0 宽表示默认 232；collapsed 时退成 64 的图标条。」领域的字段（匿名嵌入，s.field 访问不变）。
type shellSidebar struct {
	// 侧栏：0 宽表示默认 232；collapsed 时退成 64 的图标条。
	sidebarWidth     float32
	sidebarCollapsed bool
	sideDragging     bool
	// focusSidebarSearch 是折叠态点搜索图标后的一次性焦点请求：展开后
	// 把键盘焦点交给侧栏搜索框，用完即清。
	focusSidebarSearch bool
	// 新版侧栏下半「我的歌单」「收藏的歌单」两组的折叠态（对照 Cloudy
	// side_custom.go 的 mineCollapsed / savedCollapsed）。
	mineCollapsed  bool
	savedCollapsed bool

	// 布局自定义（见 layout_prefs.go）：播放栏右侧控件顺序/隐藏、侧栏分组
	// 顺序与主导航折叠。启动时由 LoadLayout 覆盖缺省。
	playerBarOrder      []string
	playerBarHidden     map[string]bool
	sidebarGroupOrder   []string
	sidebarNavCollapsed bool
}

// shellCommand 收纳 Shell 中「Ctrl+K 命令面板。」领域的字段（匿名嵌入，s.field 访问不变）。
type shellCommand struct {
	// Ctrl+K 命令面板。
	cmdOpen     bool
	cmdQuery    string
	cmdSelected int
	// autoUpdate/autoDownload 是设置页「更新」开关的显示值；每次渲染从
	// deps.UpdateStatus 同步，用户改动经 deps.SetAuto* 落盘。
	autoUpdate      bool
	autoDownload    bool
	closeToTray     bool
	closePromptOpen bool
	storageDir      string
	storageLib      string
	about           string
	accountKnown    bool
}

// shellDiag 收纳 Shell 中「设置：诊断（崩溃记录只读缓存 + 导出状态）」领域的字段（匿名嵌入，s.field 访问不变）。
type shellDiag struct {
	// --- 设置：诊断（崩溃记录只读缓存 + 导出状态） ---
	crashRecords []diag.CrashRecord
	crashLoaded  bool
	crashErr     string
	exportBusy   bool
}

// shellPlayerBar 收纳 Shell 中「播放栏」领域的字段（匿名嵌入，s.field 访问不变）。
type shellPlayerBar struct {
	// --- 播放栏 ---
	queue       Queue
	player      PlayerControl
	volume      float64
	volumeDirty bool
	miniSeek    scrubState
	seek        scrubState
	// queueClearConfirm 是「清空播放队列」的二次确认态；抽屉与 Now Playing
	// 待播清单共用同一状态。
	queueClearConfirm bool
	nowPlaying        domain.SearchSong
	hasPlaying        bool
	playErr           string
	playGen           uint64
	// accompaniment 记录当前实际播放的是伴奏版本（false=原唱）；
	// accompanimentBusy 防重复点击（切换要重新取址 + Open）；
	// accompanimentCancel 取消在途切换，切歌/自动续播时旧请求不得再 Open。
	accompaniment       bool
	accompanimentBusy   bool
	accompanimentCancel context.CancelFunc
	accompanimentReq    uint64
	// playMode 是队列播放模式的界面副本，只用于渲染与切模式；
	// 真值在队列上（Queue.Mode/SetMode），这样自动续播也走同一份状态。
	playMode string
	// playerMenuOpen 是播放栏「更多」弹层（倍速 / A-B 循环 / 定时关闭）。
	playerMenuOpen bool
	// A-B 循环的暂存点：用户先设 A 再设 B，两点都有效且 B>A 才落到播放器。
	loopHasA bool
	loopHasB bool
	loopA    time.Duration
	loopB    time.Duration
	// 睡眠定时的界面选择：动作（0=暂停 1=退出）、是否播完当前曲、自定义分钟滑杆。
	sleepAction    int
	sleepFinish    bool
	sleepCustomMin float64
	// 倍速 UI：speedUI 绑定滑杆（0.1–5），speedPreserves 是保调开关。
	// 真值在 player；这里只做界面副本（不持久化，重启回 1x）。
	speedUI        float64
	speedPreserves bool
}

// shellAudioOutput 收纳「音频输出设备」设置页状态（定义见 settings_audio.go）。
type shellAudioOutput struct {
	audioOutputLoaded    bool
	audioOutputLoading   bool
	audioOutputAvailable bool
	audioOutputBackend   string
	audioOutputDevices   []AudioOutputDevice
	audioOutputSelected  string
	audioOutputMessage   string
	audioOutputErr       string
	audioOutputBusy      bool
}

// shellLogin 收纳 Shell 中「账号 / 登录」领域的字段（匿名嵌入，s.field 访问不变）。
type shellLogin struct {
	// --- 账号 / 登录 ---
	loggedIn  bool
	nickname  string
	avatarURL string

	// 用户协议：agreementAccepted 是持久化标记的界面副本；agreementOpen 控制
	// 首帧协议对话框。authExpiredOpen 控制「登录已过期」引导框；
	// authExpiredDismissed 让用户「稍后再说」后不再被后续错误反复弹窗，
	// 直到重新登录 / 退出登录时复位。
	agreementAccepted    bool
	agreementOpen        bool
	authExpiredOpen      bool
	authExpiredDismissed bool

	loginOpen   bool
	login       loginState
	loginKey    string
	loginQR     *ui.Bitmap
	loginStatus string
	loginGen    uint64
	loginStop   chan struct{}

	// B3：登录方式切换（0=酷狗二维码, 1=QQ, 2=微信, 3=密码, 4=验证码）与其临时状态。
	loginMethod      int
	loginMethodIndex int
	qqLogin          qqLoginState
	wxKey            string

	// W5：密码登录表单。
	loginUser     string
	loginPassword string
	loginBusy     bool
	loginError    string

	// W5：手机验证码登录表单。
	smsMobile        string
	smsCode          string
	smsSending       bool
	smsBusy          bool
	smsError         string
	smsCountdown     int
	smsCountdownStop chan struct{}
	smsCandidates    []LoginSMSCandidate
	smsPendingUser   uint64

	// W6：SSA 安全验证浮层（登录挑战）。验证成功只代表回执被服务端确认，
	// 原登录仍需「已完成，重试」重新提交；界面从不伪造登录成功。
	verifyOpen    bool
	verifyState   loginVerifyState
	verifyEventID string
	verifyInfo    *domain.VerificationConfiguration
	verifyError   string
	verifySMS     string
	verifyOrigin  loginVerifyOrigin
	verifySMSUser uint64
	verifyGen     uint64
	verifyRun     uint64
	verifyCancel  context.CancelFunc
}
