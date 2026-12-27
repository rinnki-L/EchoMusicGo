package ui

// 搜索页结果页签：歌曲之外再加专辑/歌手/歌单/歌词/MV 五个按 SearchKind 分页的
// 页签。每个非歌曲页签各用一份 searchTab[T]（pagedRows 之上加 keyword/gen），
// 独立加载、独立三态，切换页签或改关键词都不会串结果。
//
// 依赖方向不变：ui 只认识 domain 的分页类型，服务层由 main.go 适配成
// ShellDeps 里的 SearchXxx 函数。

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// 搜索页签下标；顺序与 searchTabLabels 一致。
const (
	searchTabSongs = iota
	searchTabAlbums
	searchTabArtists
	searchTabPlaylists
	searchTabLyrics
	searchTabMvs
)

// searchTabLabels 是页签文案，顺序即 searchTab 下标。
var searchTabLabels = []string{"歌曲", "专辑", "歌手", "歌单", "歌词", "MV"}

// searchTab 是单个非歌曲页签的分页状态：在 pagedRows 之上记录本次关键词与
// 请求代号，用于「同一关键词只加载一次」和作废迟到响应（改词/重搜后旧结果不落地）。
type searchTab[T any] struct {
	keyword string
	gen     uint64
	pagedRows[T]
}

// resetSearchTabs 在新搜索或改词时清空所有非歌曲页签，并作废在途请求。
// 歌曲页签沿用 searchState/results，不在此处重置。
func (s *Shell) resetSearchTabs() {
	s.resetOneSearchTab(&s.albumSearch)
	s.resetOneSearchTab(&s.artistSearch)
	s.resetOneSearchTab(&s.playlistSearch)
	s.resetOneSearchTab(&s.lyricSearch)
	s.resetOneSearchTab(&s.mvSearch)
}

func (s *Shell) resetOneSearchTab[T any](tab *searchTab[T]) {
	tab.gen++ // 作废在途响应
	tab.keyword = ""
	tab.reset(stateIdle)
}

// searchTabsBar 画结果页签行；切换时清多选并触发新页签的首次加载。
func (s *Shell) searchTabsBar(c *ui.Context, t *ui.Theme) {
	if cloudySegmentedNamed(c, "搜索结果页签", &s.searchTab, searchTabLabels...) {
		// 页签切换：歌曲页签的多选下标不能带到别的列表上。
		s.sel = shellSelection{}
	}
}

// ensureSearchTabLoaded 在当前页签不是「歌曲」且尚未为当前关键词加载过时，
// 发起第 1 页请求。每帧调用是安全的：命中已加载/加载中/空/错/未接入即返回。
func (s *Shell) ensureSearchTabLoaded() {
	kw := strings.TrimSpace(s.searchKeyword)
	if kw == "" {
		return
	}
	switch s.searchTab {
	case searchTabAlbums:
		startSearchTab(s, &s.albumSearch, kw, s.deps.SearchAlbums, "未接入专辑搜索服务")
	case searchTabArtists:
		startSearchTab(s, &s.artistSearch, kw, s.deps.SearchArtists, "未接入歌手搜索服务")
	case searchTabPlaylists:
		startSearchTab(s, &s.playlistSearch, kw, s.deps.SearchPlaylists, "未接入歌单搜索服务")
	case searchTabLyrics:
		startSearchTab(s, &s.lyricSearch, kw, s.deps.SearchLyrics, "未接入歌词搜索服务")
	case searchTabMvs:
		startSearchTab(s, &s.mvSearch, kw, s.deps.SearchMvs, "MV 搜索待 MV 待办接入")
	}
}

func startSearchTab[T any](s *Shell, tab *searchTab[T], kw string,
	fetch func(context.Context, string, uint32, uint32) (*domain.Page[T], error), unavailable string) {
	// 同一关键词已经进入过非 idle 状态（加载中/已加载/空/错/未接入）就不再请求。
	if tab.keyword == kw && tab.state != stateIdle {
		return
	}
	tab.keyword = kw
	tab.gen++
	gen := tab.gen
	if fetch == nil {
		tab.reset(stateUnavailable)
		tab.err = unavailable
		return
	}
	tab.reset(stateLoading)
	go func() {
		pg, err := fetch(context.Background(), kw, 1, searchPageSize)
		s.update(func() { applySearchTab(tab, gen, 1, pg, err) })
	}()
}

// applySearchTab 把一页结果落到页签状态；gen 过期（改词/重搜）则丢弃。
func applySearchTab[T any](tab *searchTab[T], gen uint64, page uint32, pg *domain.Page[T], err error) {
	if gen != tab.gen {
		return
	}
	if page <= 1 && err != nil {
		log.Printf("ui: 搜索页签加载失败: %v", err)
	}
	var items []T
	var pageSize *uint32
	var total *uint64
	if pg != nil {
		items, pageSize, total = pg.Items, pg.PageSize, pg.Total
	}
	tab.apply(page, items, pageSize, total, err)
}

// searchTabLoadMore 追加当前页签的下一页。
func (s *Shell) searchTabLoadMore() {
	switch s.searchTab {
	case searchTabAlbums:
		loadMoreSearchTab(s, &s.albumSearch, s.deps.SearchAlbums)
	case searchTabArtists:
		loadMoreSearchTab(s, &s.artistSearch, s.deps.SearchArtists)
	case searchTabPlaylists:
		loadMoreSearchTab(s, &s.playlistSearch, s.deps.SearchPlaylists)
	case searchTabLyrics:
		loadMoreSearchTab(s, &s.lyricSearch, s.deps.SearchLyrics)
	case searchTabMvs:
		loadMoreSearchTab(s, &s.mvSearch, s.deps.SearchMvs)
	}
}

func loadMoreSearchTab[T any](s *Shell, tab *searchTab[T],
	fetch func(context.Context, string, uint32, uint32) (*domain.Page[T], error)) {
	if fetch == nil || tab.more || !tab.hasMore() {
		return
	}
	tab.more = true
	tab.moreErr = ""
	page := tab.page + 1
	kw := tab.keyword
	gen := tab.gen
	go func() {
		pg, err := fetch(context.Background(), kw, page, searchPageSize)
		s.update(func() { applySearchTab(tab, gen, page, pg, err) })
	}()
}

// searchTabBody 渲染当前非歌曲页签。各页签复用同一套三态/分页骨架，
// 仅行内容按类型不同（专辑/歌手/歌单用卡片，歌词显示摘要，MV 显示封面/时长）。
func (s *Shell) searchTabBody(c *ui.Context, t *ui.Theme) {
	switch s.searchTab {
	case searchTabAlbums:
		searchTabList(s, c, t, &s.albumSearch, "还没有找到相关专辑：换个关键词试试", albumTabMeta)
	case searchTabArtists:
		searchTabList(s, c, t, &s.artistSearch, "还没有找到相关歌手：换个关键词试试", artistTabMeta)
	case searchTabPlaylists:
		searchTabList(s, c, t, &s.playlistSearch, "还没有找到相关歌单：换个关键词试试", playlistTabMeta)
	case searchTabLyrics:
		searchTabList(s, c, t, &s.lyricSearch, "还没有找到相关歌词：换个关键词试试", lyricTabMeta)
	case searchTabMvs:
		searchTabList(s, c, t, &s.mvSearch, "还没有找到相关 MV（MV 功能待接入）：换个关键词试试", mvTabMeta)
	}
}

// searchTabList 是各页签共用的三态 + 分页列表骨架：加载骨架、空/错/未接入文案、
// 行内容、加载更多。行内容由 meta 决定标题与副文本（commit 3 换成卡片渲染）。
func searchTabList[T any](s *Shell, c *ui.Context, t *ui.Theme, tab *searchTab[T],
	empty string, meta func(T) (string, string)) {
	if tab.state == stateLoading {
		cloudySkeletonRows(c, pageShimmer(c), 6)
		return
	}
	if stateView(c, tab.state, tab.err, empty, stateViewText{
		loading:     "加载中…",
		errorMsg:    "加载失败：" + tab.err + "。可换个关键词或稍后重试",
		unavailable: tab.err,
	}) {
		return
	}
	ui.Column(c).FillWidth().Grow(1).Gap(2).Children(func() {
		s.entryList(c, &tab.list, len(tab.rows), func(i int) {
			title, sub := meta(tab.rows[i])
			body := ui.Row(c).FillWidth().Height(54).Gap(12).Padding(0, 12).
				Radius(CardRadius).AlignItems(ui.Center)
			bg := rowHoverBackground(t, false, body.Hovered())
			body = body.Background(body.AnimateColor("bg", bg, motionAnim(motionHover)))
			body.Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					if title == "" {
						title = "未知内容"
					}
					ui.Text(c, title).FontSize(BodySize).MaxLines(1).MinWidth(0)
					if sub != "" {
						ui.Text(c, sub).FontSize(CaptionSize).TextColor(t.TextMuted).MaxLines(1)
					}
				})
			})
		}).Grow(1)
		if tab.moreErr != "" {
			ui.Text(c, "加载更多失败："+tab.moreErr+"。可再点一次重试").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if tab.hasMore() {
			ui.Row(c).FillWidth().Padding(0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
				label := "加载更多"
				if tab.more {
					label = "加载中…"
				}
				if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
					s.searchTabLoadMore()
				}
			})
		}
	})
}

// ---------------- 各页签的标题/副文本 ----------------

func albumTabMeta(a domain.AlbumSummary) (string, string) {
	return albumCardText(a)
}

func artistTabMeta(a domain.ArtistSummary) (string, string) {
	title := a.Name
	if title == "" {
		title = "未知歌手"
	}
	parts := make([]string, 0, 2)
	if a.SongCount != nil {
		parts = append(parts, fmt.Sprintf("%d 首", *a.SongCount))
	}
	if a.Fans != nil {
		parts = append(parts, fmt.Sprintf("%d 粉丝", *a.Fans))
	}
	return title, strings.Join(parts, " · ")
}

func playlistTabMeta(p domain.PlaylistSummary) (string, string) {
	title := p.Title
	if title == "" {
		title = "未知歌单"
	}
	parts := make([]string, 0, 2)
	if strings.TrimSpace(p.CreatorName) != "" {
		parts = append(parts, p.CreatorName)
	}
	if p.SongCount != nil {
		parts = append(parts, fmt.Sprintf("%d 首", *p.SongCount))
	}
	return title, strings.Join(parts, " · ")
}

func lyricTabMeta(h domain.LyricHit) (string, string) {
	title := h.Song.Title
	if title == "" {
		title = "未知歌曲"
	}
	parts := make([]string, 0, 2)
	names := make([]string, 0, len(h.Song.Artists))
	for _, a := range h.Song.Artists {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	if len(names) > 0 {
		parts = append(parts, strings.Join(names, "、"))
	}
	if excerpt := strings.TrimSpace(h.Excerpt); excerpt != "" {
		parts = append(parts, excerpt)
	}
	return title, strings.Join(parts, " · ")
}

func mvTabMeta(m domain.MvSummary) (string, string) {
	title := m.Title
	if title == "" {
		title = "未知 MV"
	}
	parts := make([]string, 0, 2)
	names := make([]string, 0, len(m.Artists))
	for _, a := range m.Artists {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	if len(names) > 0 {
		parts = append(parts, strings.Join(names, "、"))
	}
	if m.DurationMS != nil {
		parts = append(parts, formatDuration(time.Duration(*m.DurationMS)*time.Millisecond))
	}
	return title, strings.Join(parts, " · ")
}
