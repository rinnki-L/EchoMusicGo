package ui

// W3 概念推荐 / 免费听 UI 状态与视图模型（尽量不散落到共享 shell_state.go）。

import (
	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// shellW3 收纳 W3「免费听页 + 概念推荐卡」的 UI 状态。
type shellW3 struct {
	// 免费听页（ai_recommend_song 无限滚动）。
	freeListenState   searchState
	freeListenErr     string
	freeListenGen     uint64
	freeListenRows    []SearchRow
	freeListenList    ui.ListState
	freeListenScroll  ui.ScrollState
	freeListenPageNum uint32
	freeListenHasMore bool
	freeListenLoading bool // 正在加载下一页（追加）
	freeListenTitle   string

	// 首页概念推荐卡（discovery_card_recommend 批处理）。
	discoveryCardsState searchState
	discoveryCardsErr   string
	discoveryCardsGen   uint64
	discoveryCards      []DiscoveryCardView
}

// FreeListenResult 是免费听一页结果（wiredeps 从 services.FreeListenSongPage 适配）。
type FreeListenResult struct {
	Songs     []domain.SearchSong
	CardTitle string
	HasMore   bool
}

// DiscoveryCardView 是一张可渲染的概念推荐卡（wiredeps 从 discoverycards.Card 适配）。
type DiscoveryCardView struct {
	Title       string
	Description string
	CoverURL    string
	Songs       []domain.SearchSong
	Groups      []DiscoveryGroupView
}

// DiscoveryGroupView 是概念卡内的标签分组（3103 风格卡）。
type DiscoveryGroupView struct {
	Title     string
	SongCount int
	Songs     []domain.SearchSong
}
