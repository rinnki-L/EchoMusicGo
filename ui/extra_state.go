package ui

// t6a 资料与推荐线的 UI 状态与视图模型集中在这里，尽量不散落到 shell_state.go
// 等 Wave-1 正在改的共享文件。所有新字段通过 Shell 的匿名嵌入 shellExtra 提供。

import (
	"probe/domain"
)

// shellExtra 收纳 t6a 六项 UI 的全部状态。
type shellExtra struct {
	// item5 歌曲听歌足迹（音乐指数 + 趋势）
	songExpState searchState
	songExpErr   string
	songExpGen   uint64
	songExpView  *SongExponentView
	songExpFor   uint64

	// item4 歌手资料增强
	artistExtraState searchState
	artistExtraErr   string
	artistExtraGen   uint64
	artistExtra      *ArtistProfileExtra
	artistExtraFor   uint64
	// 热词找歌：按 word 缓存结果/状态。
	artistHotwordState  map[string]searchState
	artistHotwordErr    map[string]string
	artistHotwordSongs  map[string][]domain.SearchSong
	artistHotwordActive string
	// 词云布局缓存：词条/权重/宽度不变时复用上一次的螺旋摆放。
	wordCloudCacheKey string
	wordCloudCache    []wordCloudPlacement

	// item6 评论排序（热门/最新）与图片
	commentSortNewest bool
	commentRankState  searchState
	commentRankErr    string
	commentRankGen    uint64

	// item7 概念免费听场景
	scenesState     searchState
	scenesErr       string
	scenesGen       uint64
	scenes          []FreeListenScene
	sceneSel        int
	sceneSongsState searchState
	sceneSongsErr   string
	sceneSongsGen   uint64
	sceneSongs      []domain.SearchSong
	sceneSongsFor   int64

	// item2 收藏智能分类
	classifyState searchState
	classifyErr   string
	classifyGen   uint64
	classify      *FavoriteClassifyView

	// item8 有声书（专辑识别增强）
	albumExtraState searchState
	albumExtraErr   string
	albumExtraGen   uint64
	albumExtra      *AlbumExtraView
	albumExtraFor   uint64

	// item8 有声书搜索
	abSearchState   searchState
	abSearchErr     string
	abSearchGen     uint64
	abSearchFor     string
	abSearchResults []AlbumExtraCard
}

// ---- item5 视图模型 ----

// SongExponentPoint 是趋势里的一个点（日期标签 + 指数值）。
type SongExponentPoint struct {
	Label string
	Value float64
}

// SongExponentView 是音乐指数 + 趋势的展示数据（services 适配目标）。
type SongExponentView struct {
	ID          string
	IndexText   string
	Rank        *uint64
	Listeners   *uint64
	RankChange  string
	IndexChange string
	Points      []SongExponentPoint
	Days        uint16
}

// ---- item4 视图模型 ----

type ArtistProfileSection struct {
	Title   string
	Content string
}

type ArtistListenerRow struct {
	Label string
	Count *uint64
}

type ArtistCollaboratorRow struct {
	Name   string
	Avatar string
	Role   string
	Songs  *uint64
}

type ArtistMemoryView struct {
	Plays       *uint64
	Duration    *uint64
	FollowDays  *uint64
	FirstListen string
	Fans        *uint64
	Total       *uint64
}

type ArtistHotwordRow struct {
	Word      string
	Frequency *uint64
}

// ArtistProfileExtra 是歌手资料增强的合并展示数据（章节/听众/作品数/合作歌手/
// 听歌足迹/热词；Failures 记录哪些子项失败，界面据此降级显示，不造假）。
type ArtistProfileExtra struct {
	Sections      []ArtistProfileSection
	Listeners     []ArtistListenerRow
	Songs         *uint64
	Albums        *uint64
	Videos        *uint64
	Collaborators []ArtistCollaboratorRow
	Memory        *ArtistMemoryView
	Hotwords      []ArtistHotwordRow
	Failures      []string
}

// ---- item6 视图模型 ----

// CommentImage 是评论配图（宽高可能缺失）。
type CommentImage struct {
	URL    string
	Width  *uint32
	Height *uint32
}

// ---- item7 视图模型 ----

// FreeListenScene 是一个可切换的概念场景。
type FreeListenScene struct {
	ID      string
	Name    string
	TagID   int64
	IconURL string
}

// ---- item2 视图模型 ----

type FavoriteClassifyCard struct {
	Key   string
	Name  string
	Type  int64
	Count int
}

type FavoriteClassifyView struct {
	Visible bool
	Minimum uint64
	Cards   []FavoriteClassifyCard
}

// ---- item8 视图模型 ----

// AlbumExtraView 是有声书识别与专辑增强展示。
type AlbumExtraView struct {
	Audiobook   bool
	Category    string
	DurationMS  *uint64
	Tags        []string
	RatingCount *uint64
}

// AlbumExtraCard 是有声书搜索的一张专辑卡。
type AlbumExtraCard struct {
	AlbumID   uint64
	Title     string
	Creator   string
	CoverURL  string
	SongCount *uint64
}
