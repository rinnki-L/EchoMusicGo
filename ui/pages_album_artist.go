package ui

// 专辑详情页与歌手详情页（S6）。
//
// 两页共用同一套纪律（见 shell.go 顶部注释与 LESSON.md §五）：
//   - 元数据与列表分别异步加载，各自带请求代号，迟到响应丢弃；
//   - 三态显式（idle/loading/loaded/empty/error/unavailable），不靠空 slice；
//   - 返回目标记录在 back 栈里，不写死页号；专辑↔歌手互跳时按 ID 重开，
//     栈深有上限，不会无限增长。
//
// 依赖方向不变：ui 只认识本文件的展示模型（AlbumInfo/ArtistInfo）与
// domain 的分页类型，服务层由 main.go 适配进来。

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// AlbumInfo 是专辑详情页的展示数据（services.AlbumService.Detail 的适配目标）。
// 只保留界面用得到的字段，不把端点 DTO 泄漏进 ui。
type AlbumInfo struct {
	ID          uint64
	Title       string
	Artists     []domain.ArtistRef
	CoverURL    string
	PublishedAt string
	Publisher   string
	// 增强字段（album_audios 联合响应）：缺省时不影响既有展示。
	Description string
	Category    string
	DurationMS  *uint64
	Tags        []string
	RatingCount *uint64
}

// ArtistInfo 是歌手详情页的展示数据（services.ArtistService.Detail 的适配目标）。
type ArtistInfo struct {
	ID          uint64
	Name        string
	AvatarURL   string
	Description string
	Fans        *uint64
	AlbumCount  *uint64
}

// pagedRows 是一组分页加载的行：第 1 页决定三态，后续页追加。
// 是否还有下一页优先按服务端 Total 判断；没有 Total 时退回「本页是否装满」
// （pageSize 来自响应本身），并在下一次拿到空页时收敛，不凭空猜总数。
type pagedRows[T any] struct {
	rows     []T
	page     uint32
	pageSize *uint32
	total    *uint64
	state    searchState
	err      string
	more     bool // 正在加载下一页
	moreErr  string
	list     ui.ListState
}

// reset 把列表置为指定状态并回到第 1 页。
func (p *pagedRows[T]) reset(state searchState) {
	*p = pagedRows[T]{state: state, page: 1}
}

// hasMore 报告服务端是否还有未加载的行。
func (p *pagedRows[T]) hasMore() bool {
	if p.state != stateLoaded {
		return false
	}
	if p.total != nil {
		return uint64(len(p.rows)) < *p.total
	}
	if p.pageSize == nil || *p.pageSize == 0 {
		return false
	}
	return len(p.rows) > 0 && uint64(len(p.rows))%uint64(*p.pageSize) == 0
}

// apply 合并一页结果。page>1 时只追加，不动首页三态；错误只影响当前页。
func (p *pagedRows[T]) apply(page uint32, items []T, pageSize *uint32, total *uint64, err error) {
	if page > 1 {
		p.more = false
		if err != nil {
			p.moreErr = briefReason(err)
			return
		}
		p.moreErr = ""
		if len(items) == 0 {
			// 服务端没有更多了：把总数收敛到已加载数，按钮随之消失。
			n := uint64(len(p.rows))
			p.total = &n
			return
		}
		p.rows = append(p.rows, items...)
		p.page = page
		if total != nil {
			p.total = total
		}
		if pageSize != nil {
			p.pageSize = pageSize
		}
		return
	}
	p.err = ""
	p.total = total
	p.pageSize = pageSize
	p.more = false
	p.moreErr = ""
	if err != nil {
		p.state = stateError
		p.err = briefReason(err)
		p.rows = nil
		return
	}
	if len(items) == 0 {
		p.state = stateEmpty
		p.rows = nil
		return
	}
	p.rows = items
	p.page = 1
	p.state = stateLoaded
	p.list = ui.ListState{}
}

// ---------------- 返回栈 ----------------

// maxBackEntries 限制返回栈深度：专辑↔歌手来回跳时不无限增长。
const maxBackEntries = 16

// navTarget 是返回栈的一项：普通页只记页号（状态本来就保留在 Shell 里），
// 专辑/歌手详情页额外记 ID 与标题，返回时按 ID 重新加载。
type navTarget struct {
	p     page
	id    uint64
	label string
}

// pushBack 记录当前页为返回目标。
func (s *Shell) pushBack() {
	s.back = append(s.back, s.currentTarget())
	if len(s.back) > maxBackEntries {
		s.back = s.back[len(s.back)-maxBackEntries:]
	}
	// 新的分支：前进历史作废（与浏览器一致）。
	s.forward = nil
}

func (s *Shell) currentTarget() navTarget {
	switch s.page {
	case pageAlbum:
		return navTarget{p: pageAlbum, id: s.albumID, label: s.albumTitle}
	case pageArtist:
		return navTarget{p: pageArtist, id: s.artistID, label: s.artistName}
	case pagePlaylist:
		return navTarget{p: pagePlaylist, label: s.detailRow.Title}
	case pageTracks:
		return navTarget{p: pageTracks, label: s.tracksTitle}
	case pageSongInfo:
		return navTarget{p: pageSongInfo, id: s.songInfoSongID}
	default:
		return navTarget{p: s.page}
	}
}

// backLabel 生成返回按钮文案；没有返回目标时退回搜索页。
func (s *Shell) backLabel() string {
	if len(s.back) == 0 {
		return "返回搜索"
	}
	last := s.back[len(s.back)-1]
	label := last.label
	if label == "" {
		switch last.p {
		case pageSearch:
			label = "搜索"
		case pageLibrary:
			label = "我的歌单"
		case pagePlaylist:
			label = "歌单"
		case pageTracks:
			label = "曲目列表"
		case pageSettings:
			label = "设置"
		case pageAlbum:
			label = "专辑"
		case pageArtist:
			label = "歌手"
		}
	}
	return "返回" + shortLabel(label, 12)
}

// shortLabel 截断过长的标题，避免返回按钮撑满一行。
func shortLabel(label string, max int) string {
	r := []rune(strings.TrimSpace(label))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

// goBack 弹出一项返回目标；详情页按 ID 重开（不压栈），其余页直接切回。
// 用 switchPage 而不是 navigate：剩下的返回层级要保留，不能整栈清空。
func (s *Shell) goBack() {
	if len(s.back) == 0 {
		// 没有来源记录时退回搜索（专辑/歌手多从搜索进入）。
		s.navigate(pageSearch)
		return
	}
	target := s.back[len(s.back)-1]
	s.back = s.back[:len(s.back)-1]
	// 后退前把当前页记进前进栈，标题栏「前进」才能回到这里。
	s.forward = append(s.forward, s.currentTarget())
	if len(s.forward) > maxBackEntries {
		s.forward = s.forward[len(s.forward)-maxBackEntries:]
	}
	switch target.p {
	case pageAlbum:
		if target.id == 0 {
			s.navigate(pageSearch)
			return
		}
		s.showAlbum(target.id, target.label)
	case pageArtist:
		if target.id == 0 {
			s.navigate(pageSearch)
			return
		}
		s.showArtist(target.id, target.label)
	default:
		s.switchPage(target.p)
	}
}

// ---------------- 专辑详情 ----------------

// openAlbum 从任意页面进入专辑详情；albumID 无效时只给提示，不切页。
func (s *Shell) openAlbum(albumID uint64, title string) {
	if albumID == 0 {
		s.notice = "这张专辑没有可用的 ID：换一个结果，或稍后重试"
		return
	}
	s.pushBack()
	s.showAlbum(albumID, title)
}

// showAlbum 切到专辑详情并重新加载（不压栈，供返回栈恢复）。
func (s *Shell) showAlbum(albumID uint64, title string) {
	s.albumID = albumID
	s.albumTitle = title
	s.albumInfo = nil
	s.albumInfoState = stateLoading
	s.albumInfoErr = ""
	s.albumSongs.reset(stateLoading)
	s.sel = shellSelection{}
	s.albumGen++
	s.albumSongGen++
	s.page = pageAlbum
	s.notice = ""
	s.loadAlbumInfo(s.albumGen)
	s.loadAlbumSongs(1, s.albumSongGen)
}

func (s *Shell) loadAlbumInfo(gen uint64) {
	if s.deps.AlbumDetail == nil {
		s.albumInfoState = stateUnavailable
		s.albumInfoErr = "未接入专辑详情服务"
		return
	}
	fetch := s.deps.AlbumDetail
	id := s.albumID
	go func() {
		info, err := fetch(context.Background(), id)
		s.update(func() { s.applyAlbumInfo(gen, info, err) })
	}()
}

func (s *Shell) applyAlbumInfo(gen uint64, info *AlbumInfo, err error) {
	if gen != s.albumGen {
		return
	}
	if err != nil {
		log.Printf("ui: 专辑详情加载失败: %v", err)
		s.albumInfoState = stateError
		s.albumInfoErr = s.briefReason(err)
		return
	}
	if info == nil {
		s.albumInfoState = stateEmpty
		s.albumInfoErr = ""
		return
	}
	s.albumInfo = info
	s.albumInfoState = stateLoaded
	if info.Title != "" {
		s.albumTitle = info.Title
	}
}

// loadAlbumSongs 拉取一页专辑曲目；page>1 时进入「加载更多」态。
// pageSize 传 0，由服务层归一化成与上游一致的默认值（album.go:27-30）。
func (s *Shell) loadAlbumSongs(page uint32, gen uint64) {
	if s.deps.AlbumSongs == nil {
		if page <= 1 {
			s.albumSongs.reset(stateUnavailable)
			s.albumSongs.err = "未接入专辑曲目服务"
		} else {
			s.albumSongs.more = false
			s.albumSongs.moreErr = "未接入专辑曲目服务"
		}
		return
	}
	if page > 1 {
		s.albumSongs.more = true
		s.albumSongs.moreErr = ""
	}
	fetch := s.deps.AlbumSongs
	id := s.albumID
	go func() {
		res, err := fetch(context.Background(), id, page, 0)
		s.update(func() { s.applyAlbumSongs(gen, page, res, err) })
	}()
}

func (s *Shell) applyAlbumSongs(gen uint64, page uint32, res *domain.Page[domain.SearchSong], err error) {
	if gen != s.albumSongGen {
		return
	}
	if page <= 1 && err != nil {
		log.Printf("ui: 专辑曲目加载失败: %v", err)
	}
	var items []domain.SearchSong
	var pageSize *uint32
	var total *uint64
	if res != nil {
		items, pageSize, total = res.Items, res.PageSize, res.Total
	}
	s.albumSongs.apply(page, mapRows(items), pageSize, total, err)
}

// loadMoreAlbumSongs 追加下一页；已有请求在途或没有下一页时不动。
func (s *Shell) loadMoreAlbumSongs() {
	if s.albumSongs.more || !s.albumSongs.hasMore() {
		return
	}
	s.loadAlbumSongs(s.albumSongs.page+1, s.albumSongGen)
}

func (s *Shell) albumPage(c *ui.Context) {
	t := c.Theme()
	s.ensureAlbumExtra()
	info := s.albumInfo
	title := s.albumTitle
	if title == "" && info != nil {
		title = info.Title
	}
	if title == "" {
		title = "专辑"
	}
	cover := ""
	if info != nil {
		cover = info.CoverURL
	}

	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconBack, s.backLabel(), s.backLabel()).Clicked() {
				s.goBack()
			}
			if s.albumInfoState == stateLoading {
				// 详情未回来：保留已知的专辑名，封面与元数据用扫光骨架占位。
				sk := pageShimmer(c)
				sk.bone(c, CoverMedia.radius(88)).Size(88, 88)
				ui.Column(c).Gap(pageHeadingGap).Grow(1).
					Label("专辑信息加载中…").Children(func() {
					cloudyDetailHeading(c, "专辑", title, "")
					sk.text(c, 13, 1.3).Width(180)
					sk.text(c, 12, 1.3).WidthPercent(38)
				})
			} else {
				s.coverElem(c, cover, 88, 88, CoverMedia)
				ui.Column(c).Gap(pageHeadingGap).Grow(1).Children(func() {
					cloudyDetailHeading(c, "专辑", title, "")
					s.albumArtistRow(c, t)
					if meta := s.albumMeta(); meta != "" {
						ui.Text(c, meta).TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1)
					}
					if extra := s.albumExtraMeta(); extra != "" {
						ui.Text(c, extra).TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1)
					}
					s.albumAudiobookTag(c, t)
					s.albumInfoStateLine(c, t)
				})
			}
			if s.albumSongs.state == stateLoaded {
				if pillButton(c, iconPlay, s.tr("播放全部"), t.Accent, t.AccentText).Clicked() {
					s.playRows(s.albumSongs.rows, 0)
				}
			}
			if s.albumSongs.state == stateLoaded && len(s.albumSongs.rows) > 0 &&
				!s.selectionActiveFor(selectionScopeAlbum) {
				if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
					s.beginSelection(selectionScopeAlbum)
				}
			}
			if s.albumID != 0 {
				s.shareButton(c, t, ShareTarget{Kind: "album", ID: strconv.FormatUint(s.albumID, 10)}, func() string { return s.albumTitle })
			}
		})
		ui.Divider(c)
		s.albumSongsSection(c, t)
	})
}

// albumArtistRow 显示歌手；有 ID 的名字可点，进入歌手详情。
func (s *Shell) albumArtistRow(c *ui.Context, t *ui.Theme) {
	if s.albumInfo == nil || len(s.albumInfo.Artists) == 0 {
		return
	}
	ui.Row(c).Gap(2).Children(func() {
		ui.Text(c, "歌手：").TextColor(t.TextMuted).FontSize(CaptionSize)
		for i, a := range s.albumInfo.Artists {
			if i > 0 {
				ui.Text(c, "、").TextColor(t.TextMuted).FontSize(CaptionSize)
			}
			name := a.Name
			if name == "" {
				name = "未知歌手"
			}
			el := ui.Text(c, name).FontSize(CaptionSize)
			if a.ID != nil && *a.ID != 0 {
				el.TextColor(t.Accent)
				if el.Clicked() {
					s.openArtist(*a.ID, name)
				}
			} else {
				el.TextColor(t.TextMuted)
			}
		}
	})
}

// albumMeta 拼「发行时间 · N 首 · 发行公司」；缺哪项就跳过哪项。
// 没有总数且还能继续加载时写「已加载 N 首」，不把部分数量冒充总数。
func (s *Shell) albumMeta() string {
	parts := make([]string, 0, 3)
	if s.albumInfo != nil && s.albumInfo.PublishedAt != "" {
		parts = append(parts, s.albumInfo.PublishedAt)
	}
	switch {
	case s.albumSongs.total != nil:
		parts = append(parts, fmt.Sprintf("%d 首", *s.albumSongs.total))
	case len(s.albumSongs.rows) > 0 && s.albumSongs.hasMore():
		parts = append(parts, fmt.Sprintf("已加载 %d 首", len(s.albumSongs.rows)))
	case len(s.albumSongs.rows) > 0:
		parts = append(parts, fmt.Sprintf("%d 首", len(s.albumSongs.rows)))
	}
	if s.albumInfo != nil && s.albumInfo.Publisher != "" {
		parts = append(parts, s.albumInfo.Publisher)
	}
	return strings.Join(parts, " · ")
}

// albumInfoStateLine 只渲染元数据的加载/失败提示；成功时不占位。
// albumExtraMeta 拼增强元数据（曲风/时长/标签/评分人数）；缺哪项跳过哪项。
func (s *Shell) albumExtraMeta() string {
	info := s.albumInfo
	if info == nil {
		return ""
	}
	parts := make([]string, 0, 4)
	if info.Category != "" {
		parts = append(parts, info.Category)
	}
	if info.DurationMS != nil && *info.DurationMS > 0 {
		secs := *info.DurationMS / 1000
		parts = append(parts, fmt.Sprintf("时长 %d:%02d", secs/60, secs%60))
	}
	if len(info.Tags) > 0 {
		parts = append(parts, strings.Join(info.Tags, "/"))
	}
	if info.RatingCount != nil && *info.RatingCount > 0 {
		parts = append(parts, fmt.Sprintf("%d 人评分", *info.RatingCount))
	}
	return strings.Join(parts, " · ")
}

func (s *Shell) albumInfoStateLine(c *ui.Context, t *ui.Theme) {
	if s.albumInfoState == stateLoading {
		// 加载中由头部扫光骨架表达，不再叠一行文字。
		return
	}
	stateView(c, s.albumInfoState, s.albumInfoErr,
		"没有找到这张专辑的详情：可能已下架。曲目仍可尝试加载", stateViewText{
			loading:     "专辑信息加载中…",
			errorMsg:    "专辑信息加载失败：" + s.albumInfoErr + "。曲目仍可尝试加载",
			unavailable: s.albumInfoErr + "；接线后会显示封面与发行信息",
		})
}

func (s *Shell) albumSongsSection(c *ui.Context, t *ui.Theme) {
	p := &s.albumSongs
	ui.Column(c).FillWidth().Grow(1).Gap(8).Children(func() {
		if p.state == stateLoading {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "曲目加载中…")
			return
		}
		if stateView(c, p.state, p.err,
			"这张专辑没有返回曲目：可以返回换一张，或稍后再看", stateViewText{
				loading:     "曲目加载中…",
				errorMsg:    "曲目加载失败：" + p.err + "。可返回后重进，或检查网络",
				unavailable: p.err,
			}) {
			return
		}
		s.selectionToolbar(c, t, selectionScopeAlbum, len(p.rows), false)
		s.trackRows(c, t, &p.list, p.rows, true, selectionScopeAlbum)
		if p.moreErr != "" {
			ui.Text(c, "加载更多失败："+p.moreErr+"。可再点一次重试").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if p.hasMore() {
			if p.more {
				ui.Text(c, "加载更多…").TextColor(t.TextMuted).FontSize(CaptionSize)
			} else if iconButton(c, iconChevronDown, "加载更多", "加载更多").Clicked() {
				s.loadMoreAlbumSongs()
			}
		}
	})
}

// ---------------- 歌手详情 ----------------

// openArtist 从任意页面进入歌手详情；artistID 无效时只给提示，不切页。
func (s *Shell) openArtist(artistID uint64, name string) {
	if artistID == 0 {
		s.notice = "这位歌手没有可用的 ID：换一个结果，或稍后重试"
		return
	}
	s.pushBack()
	s.showArtist(artistID, name)
}

// showArtist 切到歌手详情并重新加载（不压栈，供返回栈恢复）。
func (s *Shell) showArtist(artistID uint64, name string) {
	s.artistID = artistID
	s.artistName = name
	s.artistInfo = nil
	s.artistInfoState = stateLoading
	s.artistInfoErr = ""
	s.artistTab = 0
	s.artistSongs.reset(stateLoading)
	s.artistAlbums.reset(stateIdle)
	s.sel = shellSelection{}
	s.artistGen++
	s.artistSongGen++
	s.artistAlbumGen++
	s.page = pageArtist
	s.notice = ""
	s.loadArtistInfo(s.artistGen)
	s.loadArtistSongs(1, s.artistSongGen)
}

func (s *Shell) loadArtistInfo(gen uint64) {
	if s.deps.ArtistDetail == nil {
		s.artistInfoState = stateUnavailable
		s.artistInfoErr = "未接入歌手详情服务"
		return
	}
	fetch := s.deps.ArtistDetail
	id := s.artistID
	go func() {
		info, err := fetch(context.Background(), id)
		s.update(func() { s.applyArtistInfo(gen, info, err) })
	}()
}

func (s *Shell) applyArtistInfo(gen uint64, info *ArtistInfo, err error) {
	if gen != s.artistGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌手详情加载失败: %v", err)
		s.artistInfoState = stateError
		s.artistInfoErr = s.briefReason(err)
		return
	}
	if info == nil {
		s.artistInfoState = stateEmpty
		s.artistInfoErr = ""
		return
	}
	s.artistInfo = info
	s.artistInfoState = stateLoaded
	if info.Name != "" {
		s.artistName = info.Name
	}
}

// loadArtistSongs 拉取一页歌手歌曲；pageSize 传 0 用服务层默认值（artist.go:26-30）。
func (s *Shell) loadArtistSongs(page uint32, gen uint64) {
	if page <= 1 {
		s.sel = shellSelection{}
	}
	if s.deps.ArtistSongs == nil {
		if page <= 1 {
			s.artistSongs.reset(stateUnavailable)
			s.artistSongs.err = "未接入歌手歌曲服务"
		} else {
			s.artistSongs.more = false
			s.artistSongs.moreErr = "未接入歌手歌曲服务"
		}
		return
	}
	if page > 1 {
		s.artistSongs.more = true
		s.artistSongs.moreErr = ""
	}
	fetch := s.deps.ArtistSongs
	id := s.artistID
	go func() {
		res, err := fetch(context.Background(), id, page, 0)
		s.update(func() { s.applyArtistSongs(gen, page, res, err) })
	}()
}

func (s *Shell) applyArtistSongs(gen uint64, page uint32, res *domain.Page[domain.SearchSong], err error) {
	if gen != s.artistSongGen {
		return
	}
	if page <= 1 && err != nil {
		log.Printf("ui: 歌手歌曲加载失败: %v", err)
	}
	var items []domain.SearchSong
	var pageSize *uint32
	var total *uint64
	if res != nil {
		items, pageSize, total = res.Items, res.PageSize, res.Total
	}
	s.artistSongs.apply(page, mapRows(items), pageSize, total, err)
}

func (s *Shell) loadMoreArtistSongs() {
	if s.artistSongs.more || !s.artistSongs.hasMore() {
		return
	}
	s.loadArtistSongs(s.artistSongs.page+1, s.artistSongGen)
}

// ensureArtistAlbums 只在切到「专辑」且还没加载过时拉第 1 页。
func (s *Shell) ensureArtistAlbums() {
	if s.artistAlbums.state != stateIdle {
		return
	}
	s.loadArtistAlbums(1, s.artistAlbumGen)
}

func (s *Shell) loadArtistAlbums(page uint32, gen uint64) {
	if s.deps.ArtistAlbums == nil {
		if page <= 1 {
			s.artistAlbums.reset(stateUnavailable)
			s.artistAlbums.err = "未接入歌手专辑服务"
		} else {
			s.artistAlbums.more = false
			s.artistAlbums.moreErr = "未接入歌手专辑服务"
		}
		return
	}
	if page <= 1 {
		s.artistAlbums.reset(stateLoading)
	} else {
		s.artistAlbums.more = true
		s.artistAlbums.moreErr = ""
	}
	fetch := s.deps.ArtistAlbums
	id := s.artistID
	go func() {
		res, err := fetch(context.Background(), id, page, 0)
		s.update(func() { s.applyArtistAlbums(gen, page, res, err) })
	}()
}

func (s *Shell) applyArtistAlbums(gen uint64, page uint32, res *domain.Page[domain.AlbumSummary], err error) {
	if gen != s.artistAlbumGen {
		return
	}
	if page <= 1 && err != nil {
		log.Printf("ui: 歌手专辑加载失败: %v", err)
	}
	var items []domain.AlbumSummary
	var pageSize *uint32
	var total *uint64
	if res != nil {
		items, pageSize, total = res.Items, res.PageSize, res.Total
	}
	s.artistAlbums.apply(page, items, pageSize, total, err)
}

func (s *Shell) loadMoreArtistAlbums() {
	if s.artistAlbums.more || !s.artistAlbums.hasMore() {
		return
	}
	s.loadArtistAlbums(s.artistAlbums.page+1, s.artistAlbumGen)
}

func (s *Shell) artistPage(c *ui.Context) {
	t := c.Theme()
	s.ensureArtistExtra()
	name := s.artistName
	if s.artistInfo != nil && s.artistInfo.Name != "" {
		name = s.artistInfo.Name
	}
	if name == "" {
		name = "歌手"
	}
	avatar := ""
	if s.artistInfo != nil {
		avatar = s.artistInfo.AvatarURL
	}

	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconBack, s.backLabel(), s.backLabel()).Clicked() {
				s.goBack()
			}
			if s.artistInfoState == stateLoading {
				// 详情未回来：保留已知的歌手名，头像与简介用扫光骨架占位。
				sk := pageShimmer(c)
				sk.bone(c, CoverCircle.radius(88)).Size(88, 88)
				ui.Column(c).Gap(pageHeadingGap).Grow(1).
					Label("歌手信息加载中…").Children(func() {
					cloudyDetailHeading(c, "歌手", name, "")
					sk.text(c, 13, 1.3).Width(200)
					sk.text(c, 12, 1.3).WidthPercent(46)
				})
			} else {
				s.coverElem(c, avatar, 88, 88, CoverCircle)
				ui.Column(c).Gap(pageHeadingGap).Grow(1).Children(func() {
					cloudyDetailHeading(c, "歌手", name, s.artistMeta())
					if s.artistInfo != nil && s.artistInfo.Description != "" {
						ui.Text(c, s.artistInfo.Description).TextColor(t.TextMuted).
							FontSize(CaptionSize).MaxLines(3).Wrap()
					}
					s.artistInfoStateLine(c, t)
				})
			}
			if s.artistID != 0 {
				s.shareButton(c, t, ShareTarget{Kind: "artist", ID: strconv.FormatUint(s.artistID, 10)}, func() string { return s.artistName })
			}
		})
		ui.Divider(c)
		s.artistExtraSections(c, t)
		if cloudySegmentedNamed(c, "歌手内容", &s.artistTab, "热门歌曲", "专辑") {
			// 切换页签时清空多选：歌曲下标不能带到专辑列表上。
			s.sel = shellSelection{}
			if s.artistTab == 1 {
				s.ensureArtistAlbums()
			}
		}
		if s.artistTab == 1 {
			s.ensureArtistAlbums()
			s.artistAlbumsSection(c, t)
			return
		}
		s.artistSongsSection(c, t)
	})
}

// artistMeta 拼「粉丝 N · 专辑 M」；字段缺失时跳过。
func (s *Shell) artistMeta() string {
	if s.artistInfo == nil {
		return ""
	}
	parts := make([]string, 0, 2)
	if s.artistInfo.Fans != nil {
		parts = append(parts, fmt.Sprintf("粉丝 %d", *s.artistInfo.Fans))
	}
	if s.artistInfo.AlbumCount != nil {
		parts = append(parts, fmt.Sprintf("专辑 %d", *s.artistInfo.AlbumCount))
	}
	return strings.Join(parts, " · ")
}

func (s *Shell) artistInfoStateLine(c *ui.Context, t *ui.Theme) {
	if s.artistInfoState == stateLoading {
		// 加载中由头部扫光骨架表达，不再叠一行文字。
		return
	}
	stateView(c, s.artistInfoState, s.artistInfoErr,
		"没有找到这位歌手的详情：可能已下架。歌曲与专辑仍可尝试加载", stateViewText{
			loading:     "歌手信息加载中…",
			errorMsg:    "歌手信息加载失败：" + s.artistInfoErr + "。歌曲与专辑仍可尝试加载",
			unavailable: s.artistInfoErr + "；接线后会显示头像与简介",
		})
}

func (s *Shell) artistSongsSection(c *ui.Context, t *ui.Theme) {
	p := &s.artistSongs
	ui.Column(c).FillWidth().Grow(1).Gap(8).Children(func() {
		if p.state == stateLoading {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "歌曲加载中…")
			return
		}
		if stateView(c, p.state, p.err,
			"这位歌手没有返回歌曲：可以切到「专辑」，或稍后再看", stateViewText{
				loading:     "歌曲加载中…",
				errorMsg:    "歌曲加载失败：" + p.err + "。可返回后重进，或检查网络",
				unavailable: p.err,
			}) {
			return
		}
		if !s.selectionActiveFor(selectionScopeArtistSongs) {
			if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
				s.beginSelection(selectionScopeArtistSongs)
			}
		}
		s.selectionToolbar(c, t, selectionScopeArtistSongs, len(p.rows), false)
		s.trackRows(c, t, &p.list, p.rows, true, selectionScopeArtistSongs)
		if p.moreErr != "" {
			ui.Text(c, "加载更多失败："+p.moreErr+"。可再点一次重试").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if p.hasMore() {
			if p.more {
				ui.Text(c, "加载更多…").TextColor(t.TextMuted).FontSize(CaptionSize)
			} else if iconButton(c, iconChevronDown, "加载更多", "加载更多").Clicked() {
				s.loadMoreArtistSongs()
			}
		}
	})
}

func (s *Shell) artistAlbumsSection(c *ui.Context, t *ui.Theme) {
	p := &s.artistAlbums
	ui.Column(c).FillWidth().Grow(1).Gap(8).Children(func() {
		if p.state == stateLoading {
			cloudySkeletonCardsLabeled(c, pageShimmer(c), 8, "专辑加载中…")
			return
		}
		if stateView(c, p.state, p.err,
			"这位歌手没有返回专辑：可以切回「热门歌曲」，或稍后再看", stateViewText{
				loading:     "专辑加载中…",
				errorMsg:    "专辑加载失败：" + p.err + "。可返回后重进，或检查网络",
				unavailable: p.err,
				idle:        "尚未加载专辑：切到「专辑」会开始加载",
			}) {
			return
		}
		// 「共 N 张」+ 专辑网格（对照上游 ArtistDetailPage.qml 的 artistAlbumGrid：
		// ContentCard 网格 + 总数行）。
		ui.Text(c, albumCountLine(p)).TextColor(t.TextMuted).FontSize(CaptionSize)
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
					for i := range p.rows {
						album := p.rows[i]
						title, meta := albumCardText(album)
						s.contentCard(c, t, ContentCard{
							Title:    title,
							Subtitle: meta,
							CoverURL: album.CoverURL,
							Width:    150,
							Cover:    CoverCard,
							OnClick: func() {
								if album.ID == nil || *album.ID == 0 {
									s.notice = "这张专辑没有可用的 ID：换一张试试"
									return
								}
								s.openAlbum(*album.ID, album.Title)
							},
						})
					}
				})
				if p.moreErr != "" {
					ui.Text(c, "加载更多失败："+p.moreErr+"。可再点一次重试").
						TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				}
				if p.hasMore() {
					if p.more {
						ui.Text(c, "加载更多…").TextColor(t.TextMuted).FontSize(CaptionSize)
					} else if iconButton(c, iconChevronDown, "加载更多", "加载更多").Clicked() {
						s.loadMoreArtistAlbums()
					}
				}
			})
		})
	})
}

// albumCardText 取专辑卡的标题与副文本（艺人 · 年份）；缺项时简洁回退。
func albumCardText(album domain.AlbumSummary) (title, subtitle string) {
	title = album.Title
	if title == "" {
		title = "未知专辑"
	}
	parts := make([]string, 0, 2)
	if len(album.Artists) > 0 {
		names := make([]string, 0, len(album.Artists))
		for _, a := range album.Artists {
			if a.Name != "" {
				names = append(names, a.Name)
			}
		}
		if len(names) > 0 {
			parts = append(parts, strings.Join(names, "、"))
		}
	}
	if y := albumYear(album.PublishedAt); y != "" {
		parts = append(parts, y)
	}
	if len(parts) == 0 {
		parts = append(parts, "专辑")
	}
	return title, strings.Join(parts, " · ")
}

// albumCountLine 拼「共 N 张」；优先用服务端 total，没有时按已加载数。
func albumCountLine(p *pagedRows[domain.AlbumSummary]) string {
	if p.total != nil {
		return fmt.Sprintf("共 %d 张", *p.total)
	}
	return fmt.Sprintf("共 %d 张", len(p.rows))
}

// albumYear 取发行时间的年份部分（服务端形如 2004-08-03）。
func albumYear(publishedAt string) string {
	p := strings.TrimSpace(publishedAt)
	if len(p) >= 4 {
		return p[:4]
	}
	return p
}

// parseAlbumID 把搜索结果里的文本专辑 ID 解析成 uint64；空/非数字/0
// 都按「不可点」处理，避免点出一个必然失败的详情页。
func parseAlbumID(raw string) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}
