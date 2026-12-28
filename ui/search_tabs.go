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
	searchTabUsers
)

// searchTabLabels 是页签文案，顺序即 searchTab 下标。「用户」页签没有对应的
// 上游搜索端点（echo-api search.rs 的 SearchKind 只有 song/album/audiobook/
// author/special/lyric/mv），因此诚实显示「暂不支持用户搜索」，不伪造结果。
var searchTabLabels = []string{"歌曲", "专辑", "歌手", "歌单", "歌词", "MV", "用户"}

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
	s.resetOneSearchTab(&s.userSearch)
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
		startSearchTab(s, &s.mvSearch, kw, s.deps.SearchMvs, "未接入 MV 搜索服务")
	case searchTabUsers:
		// 上游 echo-api 的 search 不支持 kind=user，也没有独立的用户搜索端点；
		// 传 nil fetch 走「未接入」分支，诚实说明，不伪造用户结果。
		startSearchTab(s, &s.userSearch, kw, nil, "暂不支持用户搜索")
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

// searchTabBody 按当前页签渲染对应结果：专辑/歌手/歌单用内容卡，歌词行显示
// 摘要，MV 行显示封面/时长。各页签共用 searchTabStatus/searchTabFooter。
func (s *Shell) searchTabBody(c *ui.Context, t *ui.Theme) {
	switch s.searchTab {
	case searchTabAlbums:
		s.albumSearchBody(c, t)
	case searchTabArtists:
		s.artistSearchBody(c, t)
	case searchTabPlaylists:
		s.playlistSearchBody(c, t)
	case searchTabLyrics:
		s.lyricSearchBody(c, t)
	case searchTabMvs:
		s.mvSearchBody(c, t)
	case searchTabUsers:
		s.userSearchBody(c, t)
	}
}

// searchTabStatus 渲染空/错/未接入/idle 文案；加载态由各 body 用骨架单独处理。
func searchTabStatus[T any](c *ui.Context, tab *searchTab[T], empty string) bool {
	return stateView(c, tab.state, tab.err, empty, stateViewText{
		loading:     "加载中…",
		errorMsg:    "加载失败：" + tab.err + "。可换个关键词或稍后重试",
		unavailable: tab.err,
	})
}

// searchTabFooter 渲染「加载更多失败」提示与「加载更多」胶囊。
func searchTabFooter[T any](s *Shell, c *ui.Context, t *ui.Theme, tab *searchTab[T]) {
	if tab.moreErr != "" {
		ui.Text(c, "加载更多失败："+tab.moreErr+"。可再点一次重试").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	}
	if !tab.hasMore() {
		return
	}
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

// searchCardGrid 是专辑/歌手/歌单页签共用的卡片网格：加载骨架、三态、
// 响应式网格 + 加载更多。build 给出单张 ContentCard 的标题/封面/形态。
func searchCardGrid[T any](s *Shell, c *ui.Context, t *ui.Theme, tab *searchTab[T],
	empty, skeletonLabel string, build func(item T, width float32) ContentCard) {
	if tab.state == stateLoading {
		cloudySkeletonCardsLabeled(c, pageShimmer(c), 8, skeletonLabel)
		return
	}
	if searchTabStatus(c, tab, empty) {
		return
	}
	cols := s.homeColumns(c, 150)
	width := s.homeCardWidth(c, cols)
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Grid(c).Columns(cols).GapX(20).GapY(28).Children(func() {
				for i := range tab.rows {
					s.contentCard(c, t, build(tab.rows[i], width))
				}
			})
			searchTabFooter(s, c, t, tab)
		})
	})
}

func (s *Shell) albumSearchBody(c *ui.Context, t *ui.Theme) {
	searchCardGrid(s, c, t, &s.albumSearch, "还没有找到相关专辑：换个关键词试试", "专辑加载中…",
		func(a domain.AlbumSummary, width float32) ContentCard {
			title, sub := albumCardText(a)
			return ContentCard{
				Title: title, Subtitle: sub, CoverURL: a.CoverURL, Width: width, Cover: CoverCard,
				OnClick: func() { s.openSearchAlbum(a.ID, title) },
			}
		})
}

func (s *Shell) artistSearchBody(c *ui.Context, t *ui.Theme) {
	searchCardGrid(s, c, t, &s.artistSearch, "还没有找到相关歌手：换个关键词试试", "歌手加载中…",
		func(a domain.ArtistSummary, width float32) ContentCard {
			title, sub := artistTabMeta(a)
			return ContentCard{
				Title: title, Subtitle: sub, CoverURL: a.AvatarURL, Width: width, Cover: CoverCircle,
				OnClick: func() { s.openSearchArtist(a.ID, title) },
			}
		})
}

func (s *Shell) playlistSearchBody(c *ui.Context, t *ui.Theme) {
	searchCardGrid(s, c, t, &s.playlistSearch, "还没有找到相关歌单：换个关键词试试", "歌单加载中…",
		func(p domain.PlaylistSummary, width float32) ContentCard {
			title, sub := playlistTabMeta(p)
			return ContentCard{
				Title: title, Subtitle: sub, CoverURL: p.CoverURL, Width: width, Cover: CoverCard,
				OnClick: func() { s.openSearchPlaylist(p) },
			}
		})
}

// lyricSearchBody 用行列表显示歌词命中：标题 + 「歌手 · 歌词摘要」。
func (s *Shell) lyricSearchBody(c *ui.Context, t *ui.Theme) {
	tab := &s.lyricSearch
	if tab.state == stateLoading {
		cloudySkeletonRows(c, pageShimmer(c), 8)
		return
	}
	if searchTabStatus(c, tab, "还没有找到相关歌词：换个关键词试试") {
		return
	}
	ui.Column(c).FillWidth().Grow(1).Gap(2).Children(func() {
		s.entryList(c, &tab.list, len(tab.rows), func(i int) {
			h := tab.rows[i]
			title, sub := lyricTabMeta(h)
			body := ui.Row(c).FillWidth().Height(58).Gap(12).Padding(0, 12).
				Radius(CardRadius).AlignItems(ui.Center)
			bg := rowHoverBackground(t, false, body.Hovered())
			body = body.Background(body.AnimateColor("bg", bg, motionAnim(motionHover)))
			body.Children(func() {
				s.coverElem(c, h.Song.CoverURL, 38, 38, CoverMedia)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, title).FontSize(BodySize).MaxLines(1).MinWidth(0)
					if sub != "" {
						ui.Text(c, sub).FontSize(CaptionSize).TextColor(t.TextMuted).MaxLines(1)
					}
				})
			})
			if body.RowClicked() {
				s.openLyricHit(h)
			}
		}).Grow(1)
		searchTabFooter(s, c, t, tab)
	})
}

// mvSearchBody 用行列表显示 MV 命中：封面 + 标题 + 「歌手 · 时长」。
func (s *Shell) mvSearchBody(c *ui.Context, t *ui.Theme) {
	tab := &s.mvSearch
	if tab.state == stateLoading {
		cloudySkeletonRows(c, pageShimmer(c), 8)
		return
	}
	if searchTabStatus(c, tab, "没有找到相关 MV，换个关键词试试") {
		return
	}
	ui.Column(c).FillWidth().Grow(1).Gap(2).Children(func() {
		s.entryList(c, &tab.list, len(tab.rows), func(i int) {
			m := tab.rows[i]
			title, sub := mvTabMeta(m)
			body := ui.Row(c).FillWidth().Height(58).Gap(12).Padding(0, 12).
				Radius(CardRadius).AlignItems(ui.Center)
			bg := rowHoverBackground(t, false, body.Hovered())
			body = body.Background(body.AnimateColor("bg", bg, motionAnim(motionHover)))
			body.Children(func() {
				s.coverElem(c, mvCoverURL(m), 64, 38, CoverMedia)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, title).FontSize(BodySize).MaxLines(1).MinWidth(0)
					if sub != "" {
						ui.Text(c, sub).FontSize(CaptionSize).TextColor(t.TextMuted).MaxLines(1)
					}
				})
			})
			if body.RowClicked() {
				s.openMvHit(m)
			}
		}).Grow(1)
		searchTabFooter(s, c, t, tab)
	})
}

// userSearchBody：上游 search 不支持 kind=user、也没有独立用户搜索端点，
// 这里始终显示诚实的「暂不支持用户搜索」说明，不伪造用户列表。
func (s *Shell) userSearchBody(c *ui.Context, _ *ui.Theme) {
	searchTabStatus(c, &s.userSearch, "")
}

// ---------------- 各页签的标题/副文本 ----------------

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

// ---------------- 结果跳转 ----------------

// openSearchAlbum 从专辑卡进专辑详情；ID 无效时只提示，不切页。
func (s *Shell) openSearchAlbum(id *uint64, title string) {
	if id == nil || *id == 0 {
		s.notice = "这张专辑没有可用的 ID：换一个结果试试"
		return
	}
	s.openAlbum(*id, title)
}

// openSearchArtist 从歌手卡进歌手详情；ID 无效时只提示，不切页。
func (s *Shell) openSearchArtist(id *uint64, name string) {
	if id == nil || *id == 0 {
		s.notice = "这位歌手没有可用的 ID：换一个结果试试"
		return
	}
	s.openArtist(*id, name)
}

// openSearchPlaylist 从歌单卡进歌单详情：搜索结果只有公开标识（global id），
// 以只读「公开歌单」形式打开，曲目走 CollectedPlaylistTracks 两跳。
func (s *Shell) openSearchPlaylist(p domain.PlaylistSummary) {
	gid := strings.TrimSpace(p.GlobalID)
	if gid == "" {
		s.notice = "这个歌单没有可用的公开标识：换一个歌单试试"
		return
	}
	row := PlaylistRow{
		Title:    p.Title,
		CoverURL: p.CoverURL,
		Kind:     "public",
		GlobalID: gid,
	}
	if p.SongCount != nil {
		row.SongCount = int(*p.SongCount)
	}
	s.openPlaylist(row)
}

// openLyricHit 处理歌词命中点击：歌词本身是歌曲级命中，先按该歌播放。
// 独立的「歌词来源/详情」弹层属歌词线待办（ffdd0724），落地后再改路由过去。
func (s *Shell) openLyricHit(h domain.LyricHit) {
	song := domain.SearchSong{SongSummary: h.Song, Metadata: h.Metadata}
	// 歌词命中是直接播放：把目标歌同步到队列，避免下一帧 syncQueueCurrent
	// 用旧队列当前曲把界面/歌词拉回去（音频已在新曲上）。
	if s.queue != nil {
		s.queue.Replace([]domain.SearchSong{song})
		s.queue.SetIndex(0)
	}
	s.playSong(song)
}

// openMvHit 处理 MV 命中点击：进入 MV 详情/播放页（video_detail + video_url，
// 视频用 MyGo 系统媒体框架播放）。ID 与 hash 都缺失时才提示，不造假。
func (s *Shell) openMvHit(m domain.MvSummary) {
	s.openMV(m)
}
