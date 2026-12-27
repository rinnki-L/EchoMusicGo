package ui

// t6b 传输线 UI 状态与视图模型（概念听歌排行/云历史、听歌偏好、多账号、
// 备份恢复、云盘上传）。集中放一处，Shell 只嵌一个 shellTransport。
//
// 这些类型是「界面视图模型」：wiredeps 从 services 映射过来，ui 不直接 import
// services，也不把 api DTO 泄漏进界面。

import (
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// ListenRankView 是一页概念听歌排行 + 累计统计（services.YouthListenRank 适配）。
type ListenRankView struct {
	ListenTotal  *uint64
	TotalWeek    *uint64
	TotalHistory *uint64
	Songs        []domain.SearchSong
}

// YouthHistoryItem 是一条概念云历史。
type YouthHistoryItem struct {
	Song      domain.SearchSong
	PlayCount *uint64
	PlayedAt  time.Time
}

// YouthHistoryPage 是一页概念云历史（services.YouthPlayHistoryPage 适配）。
type YouthHistoryPage struct {
	Items   []YouthHistoryItem
	Cursor  string
	HasMore bool
}

// PreferenceWeightView 是一个权重偏好（语言/风格/推荐）的展示串。
type PreferenceWeightView struct {
	Encoded string // 原始编码串（可能为空）
	Summary string // 可读摘要（解析后的键=值，或空）
}

// PreferenceView 是听歌偏好设置页的数据（services user_preference 适配）。
type PreferenceView struct {
	RecommendationMode string
	Gender             string
	Age                string
	Languages          PreferenceWeightView
	Styles             PreferenceWeightView
	Recommendation     PreferenceWeightView
}

// PreferencePatch 是差分更新：nil 表示不改该字段。
type PreferencePatch struct {
	RecommendationMode *string
	Gender             *string
	Age                *string
}

// AccountRow 是多账号列表的一行（不含凭证）。
type AccountRow struct {
	UserID    uint64
	Nickname  string
	AvatarURL string
	Active    bool
}

// shellTransport 收纳 t6b 五个 UI 领域的状态。
type shellTransport struct {
	// --- 概念听歌排行 / 云历史页 ---
	youthTab            int // 0=排行 1=云历史
	youthKind           int // 0=周 1=全部
	youthRank           *ListenRankView
	youthRankState      searchState
	youthRankErr        string
	youthRankGen        uint64
	youthRankList       ui.ListState
	youthHistory        *YouthHistoryPage
	youthHistoryState   searchState
	youthHistoryErr     string
	youthHistoryGen     uint64
	youthHistoryList    ui.ListState
	youthHistoryCursor  string
	youthHistoryHasMore bool
	youthHistoryMore    bool
	youthHistoryMoreErr string

	// --- 听歌偏好设置 ---
	pref            *PreferenceView
	prefState       searchState
	prefErr         string
	prefGen         uint64
	prefBusy        bool
	prefModeInput   string
	prefGenderInput string
	prefAgeInput    string
	prefBaseMode    string
	prefBaseGender  string
	prefBaseAge     string

	// --- 多账号切换 / 删除 ---
	accounts         []AccountRow
	accountsState    searchState
	accountsErr      string
	accountsGen      uint64
	accountsBusy     bool
	accountsLoaded   bool
	accountsDeleteID uint64
	// 实验性粘贴导入账号。
	accountImportText string
	accountImportBusy bool
	accountImportMsg  string
	// 开机自启（仅 Linux，懒加载）。
	autostartEnabled bool
	autostartLoaded  bool
	// 网络增强（DoH / 系统代理，懒加载）。
	netDohEnabled   bool
	netDohLoaded    bool
	netProxyEnabled bool
	netProxyLoaded  bool

	// --- 备份恢复 ---
	backupPass string
	backupBusy bool
}
