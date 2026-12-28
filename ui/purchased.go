package ui

// 「已购音乐」页：已购单曲列表 + 已购专辑网格（从「我的」页资产卡进入）。
// 对照上游 Purchased/PurchasedPage.qml：单曲用共享曲目列表（播放全部/多选/右键），
// 专辑用卡片网格。数据来自 services.AssetService.PurchasedSongs/PurchasedAlbums
// （user_purchased_songs / user_purchased_albums）。
//
// 单曲、专辑各自分页与三态；未登录显示登录引导。

import (
	"context"
	"fmt"
	"log"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// shellPurchased 收纳「已购音乐」页状态（匿名嵌入，s.purchased.x 访问）。
type shellPurchased struct {
	purTab int // 0 = 单曲，1 = 专辑

	purSongRows    []SearchRow
	purSongState   searchState
	purSongErr     string
	purSongGen     uint64
	purSongPage    uint32
	purSongTotal   *uint64
	purSongMore    bool
	purSongMoreErr string
	purSongList    ui.ListState

	purAlbumRows    []domain.AlbumSummary
	purAlbumState   searchState
	purAlbumErr     string
	purAlbumGen     uint64
	purAlbumPage    uint32
	purAlbumTotal   *uint64
	purAlbumMore    bool
	purAlbumMoreErr string
}

// openPurchased 进入已购音乐页并从第一页开始加载（未登录仍进入，页面给登录引导）。
// 先标回 idle 再 navigate：由 switchPage 的 ensurePurchased 统一拉取一次，避免
// 与这里的显式调用重复发两轮请求。
func (s *Shell) openPurchased() {
	s.purchased.purSongState = stateIdle
	s.purchased.purAlbumState = stateIdle
	s.navigate(pagePurchased)
}

func (s *Shell) ensurePurchased() {
	if s.purchased.purSongState != stateIdle || s.purchased.purAlbumState != stateIdle {
		return
	}
	if !s.loggedIn {
		return
	}
	s.loadPurchasedSongs(1)
	s.loadPurchasedAlbums(1)
}

// loadPurchasedSongs 拉一页已购单曲；page>1 时追加。
func (s *Shell) loadPurchasedSongs(page uint32) {
	s.purchased.purSongGen++
	gen := s.purchased.purSongGen
	s.purchased.purSongErr = ""
	if !s.loggedIn {
		s.purchased.purSongState = stateEmpty
		s.purchased.purSongRows = nil
		return
	}
	if s.deps.PurchasedSongs == nil {
		s.purchased.purSongState = stateUnavailable
		s.purchased.purSongErr = "未接入已购音乐服务"
		return
	}
	if page <= 1 {
		s.purchased.purSongState = stateLoading
		s.sel = shellSelection{}
	} else {
		s.purchased.purSongMore = true
		s.purchased.purSongMoreErr = ""
	}
	fetch := s.deps.PurchasedSongs
	go func() {
		res, err := fetch(context.Background(), page, 0)
		s.update(func() { s.applyPurchasedSongs(gen, page, res, err) })
	}()
}

func (s *Shell) applyPurchasedSongs(gen uint64, page uint32, res *domain.Page[domain.SearchSong], err error) {
	if gen != s.purchased.purSongGen {
		return
	}
	if page > 1 {
		s.purchased.purSongMore = false
		if err != nil {
			s.purchased.purSongMoreErr = s.briefReason(err)
			return
		}
		if res == nil || len(res.Items) == 0 {
			n := uint64(len(s.purchased.purSongRows))
			s.purchased.purSongTotal = &n
			return
		}
		s.purchased.purSongRows = append(s.purchased.purSongRows, mapRows(res.Items)...)
		s.purchased.purSongPage = page
		s.purchased.purSongTotal = res.Total
		return
	}
	if err != nil {
		log.Printf("ui: 已购单曲加载失败: %v", err)
		s.purchased.purSongState = stateError
		s.purchased.purSongErr = s.briefReason(err)
		s.purchased.purSongRows = nil
		return
	}
	s.purchased.purSongTotal = nil
	var items []domain.SearchSong
	if res != nil {
		items = res.Items
		s.purchased.purSongTotal = res.Total
	}
	if len(items) == 0 {
		s.purchased.purSongState = stateEmpty
		s.purchased.purSongRows = nil
		return
	}
	s.purchased.purSongRows = mapRows(items)
	s.purchased.purSongState = stateLoaded
	s.purchased.purSongPage = 1
	s.purchased.purSongList = ui.ListState{}
}

func (s *Shell) loadMorePurchasedSongs() {
	if s.purchased.purSongMore || !purchasedSongsHasMore(&s.purchased) {
		return
	}
	s.loadPurchasedSongs(s.purchased.purSongPage + 1)
}

func purchasedSongsHasMore(p *shellPurchased) bool {
	if p.purSongState != stateLoaded {
		return false
	}
	if p.purSongTotal != nil {
		return uint64(len(p.purSongRows)) < *p.purSongTotal
	}
	return false
}

// loadPurchasedAlbums 拉一页已购专辑。
func (s *Shell) loadPurchasedAlbums(page uint32) {
	s.purchased.purAlbumGen++
	gen := s.purchased.purAlbumGen
	s.purchased.purAlbumErr = ""
	if !s.loggedIn {
		s.purchased.purAlbumState = stateEmpty
		s.purchased.purAlbumRows = nil
		return
	}
	if s.deps.PurchasedAlbums == nil {
		s.purchased.purAlbumState = stateUnavailable
		s.purchased.purAlbumErr = "未接入已购专辑服务"
		return
	}
	if page <= 1 {
		s.purchased.purAlbumState = stateLoading
	} else {
		s.purchased.purAlbumMore = true
		s.purchased.purAlbumMoreErr = ""
	}
	fetch := s.deps.PurchasedAlbums
	go func() {
		res, err := fetch(context.Background(), page, 0)
		s.update(func() { s.applyPurchasedAlbums(gen, page, res, err) })
	}()
}

func (s *Shell) applyPurchasedAlbums(gen uint64, page uint32, res *domain.Page[domain.AlbumSummary], err error) {
	if gen != s.purchased.purAlbumGen {
		return
	}
	if page > 1 {
		s.purchased.purAlbumMore = false
		if err != nil {
			s.purchased.purAlbumMoreErr = s.briefReason(err)
			return
		}
		if res == nil || len(res.Items) == 0 {
			n := uint64(len(s.purchased.purAlbumRows))
			s.purchased.purAlbumTotal = &n
			return
		}
		s.purchased.purAlbumRows = append(s.purchased.purAlbumRows, res.Items...)
		s.purchased.purAlbumPage = page
		s.purchased.purAlbumTotal = res.Total
		return
	}
	if err != nil {
		log.Printf("ui: 已购专辑加载失败: %v", err)
		s.purchased.purAlbumState = stateError
		s.purchased.purAlbumErr = s.briefReason(err)
		s.purchased.purAlbumRows = nil
		return
	}
	var items []domain.AlbumSummary
	s.purchased.purAlbumTotal = nil
	if res != nil {
		items = res.Items
		s.purchased.purAlbumTotal = res.Total
	}
	if len(items) == 0 {
		s.purchased.purAlbumState = stateEmpty
		s.purchased.purAlbumRows = nil
		return
	}
	s.purchased.purAlbumRows = items
	s.purchased.purAlbumState = stateLoaded
	s.purchased.purAlbumPage = 1
}

func (s *Shell) loadMorePurchasedAlbums() {
	p := &s.purchased
	if p.purAlbumMore || p.purAlbumState != stateLoaded {
		return
	}
	if p.purAlbumTotal != nil && uint64(len(p.purAlbumRows)) >= *p.purAlbumTotal {
		return
	}
	s.loadPurchasedAlbums(p.purAlbumPage + 1)
}

func (s *Shell) purchasedPage(c *ui.Context) {
	t := c.Theme()
	p := &s.purchased
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "已购音乐", "浏览您已购买的单曲和专辑，随时畅听", func() {
			if !s.loggedIn {
				return
			}
			if p.purTab == 0 && p.purSongState == stateLoaded && len(p.purSongRows) > 0 {
				if pillButton(c, iconPlay, s.tr("播放全部"), t.Accent, t.AccentText).Clicked() {
					s.playRows(p.purSongRows, 0)
				}
				if !s.selectionActiveFor(selectionScopePurchased) {
					if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
						s.beginSelection(selectionScopePurchased)
					}
				}
			}
			if iconButton(c, iconRefresh, "刷新", "刷新已购音乐").Clicked() {
				s.loadPurchasedSongs(1)
				s.loadPurchasedAlbums(1)
			}
		})

		if !s.loggedIn {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "未登录：已购音乐属于账号数据，扫码登录后即可查看。").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		if cloudySegmentedNamed(c, "已购内容", &p.purTab, "单曲", "专辑") {
			// 切换页签时清空多选：单曲下标不能带到专辑网格上。
			s.sel = shellSelection{}
		}
		if p.purTab == 0 {
			s.purchasedSongsSection(c, t)
			return
		}
		s.purchasedAlbumsSection(c, t)
	})
}

func (s *Shell) purchasedSongsSection(c *ui.Context, t *ui.Theme) {
	p := &s.purchased
	if p.purSongState == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "已购单曲加载中")
		return
	}
	if stateView(c, p.purSongState, p.purSongErr,
		"还没有已购单曲：购买的单曲会展示在这里", stateViewText{
			loading:     "已购单曲加载中…",
			errorMsg:    "已购单曲加载失败：" + p.purSongErr,
			unavailable: p.purSongErr,
			idle:        "已购单曲尚未加载，可点「刷新」",
		}) {
		return
	}
	s.selectionToolbar(c, t, selectionScopePurchased, len(p.purSongRows), false)
	s.trackRows(c, t, &p.purSongList, p.purSongRows, true, selectionScopePurchased)
	if p.purSongMoreErr != "" {
		ui.Text(c, "加载更多失败："+p.purSongMoreErr+"。可再点一次重试").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	}
	if purchasedSongsHasMore(p) {
		if p.purSongMore {
			ui.Text(c, "加载更多…").TextColor(t.TextMuted).FontSize(CaptionSize)
		} else if iconButton(c, iconChevronDown, "加载更多", "加载更多").Clicked() {
			s.loadMorePurchasedSongs()
		}
	}
}

func (s *Shell) purchasedAlbumsSection(c *ui.Context, t *ui.Theme) {
	p := &s.purchased
	if p.purAlbumState == stateLoading {
		cloudySkeletonCardsLabeled(c, pageShimmer(c), 8, "已购专辑加载中")
		return
	}
	if stateView(c, p.purAlbumState, p.purAlbumErr,
		"还没有已购专辑：购买的专辑会展示在这里", stateViewText{
			loading:     "已购专辑加载中…",
			errorMsg:    "已购专辑加载失败：" + p.purAlbumErr,
			unavailable: p.purAlbumErr,
			idle:        "已购专辑尚未加载，可点「刷新」",
		}) {
		return
	}
	ui.Text(c, purchasedAlbumCountLine(p)).TextColor(t.TextMuted).FontSize(CaptionSize)
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
				for i := range p.purAlbumRows {
					album := p.purAlbumRows[i]
					title, meta := albumCardText(album)
					al := album
					s.contentCard(c, t, ContentCard{
						Title:    title,
						Subtitle: meta,
						CoverURL: album.CoverURL,
						Width:    150,
						Cover:    CoverCard,
						OnClick: func() {
							if al.ID == nil || *al.ID == 0 {
								s.notice = "这张专辑没有可用的 ID：换一张试试"
								return
							}
							s.openAlbum(*al.ID, al.Title)
						},
					})
				}
			})
			if p.purAlbumMoreErr != "" {
				ui.Text(c, "加载更多失败："+p.purAlbumMoreErr+"。可再点一次重试").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			}
			if p.purAlbumMore || (p.purAlbumTotal != nil && uint64(len(p.purAlbumRows)) < *p.purAlbumTotal) {
				if p.purAlbumMore {
					ui.Text(c, "加载更多…").TextColor(t.TextMuted).FontSize(CaptionSize)
				} else if iconButton(c, iconChevronDown, "加载更多", "加载更多").Clicked() {
					s.loadMorePurchasedAlbums()
				}
			}
		})
	})
}

func purchasedAlbumCountLine(p *shellPurchased) string {
	if p.purAlbumTotal != nil {
		return fmt.Sprintf("共 %d 张", *p.purAlbumTotal)
	}
	return fmt.Sprintf("共 %d 张", len(p.purAlbumRows))
}
