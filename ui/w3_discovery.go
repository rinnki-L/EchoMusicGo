package ui

// W3「免费听页 + 概念推荐卡」的加载与渲染。
//
//   - 免费听页：ai_recommend_song 无限滚动（next 分页），结果接 player.Queue
//     可播放。对照上游 Discovery/FreeListenPage.qml。
//   - 首页概念推荐卡：discovery_card_recommend 批处理，按卡渲染多类内容
//     （歌曲行 + 标签分组），点卡/分组进对应曲目列表。对照
//     Discovery/DiscoveryRecommendations + RecommendationFeed。
//
// 依赖方向不变：ui 只读 Shell 状态与 deps，不 import services。

import (
	"context"
	"fmt"
	"log"

	"github.com/egoist/mygo/ui"
)

// ---------------- 免费听页 ----------------

func (s *Shell) ensureFreeListen() {
	if s.deps.FreeListenSongPage == nil {
		if s.freeListenState == stateIdle {
			s.freeListenState = stateUnavailable
		}
		return
	}
	if s.freeListenState == stateIdle {
		s.loadFreeListenPage(1)
	}
}

func (s *Shell) reloadFreeListen() { s.loadFreeListenPage(1) }

// loadFreeListenPage 拉一页；page<=1 视为重载（清空重来），否则追加。
func (s *Shell) loadFreeListenPage(page uint32) {
	fetch := s.deps.FreeListenSongPage
	if fetch == nil {
		return
	}
	if page <= 1 {
		s.freeListenGen++
		s.freeListenRows = nil
		s.freeListenList = ui.ListState{}
		s.freeListenPageNum = 0
		s.freeListenHasMore = false
		s.freeListenLoading = false
		s.freeListenState = stateLoading
		s.freeListenErr = ""
		s.freeListenTitle = ""
	} else {
		if s.freeListenLoading || !s.freeListenHasMore {
			return
		}
		s.freeListenLoading = true
	}
	gen := s.freeListenGen
	go func() {
		res, err := fetch(context.Background(), page, 30)
		s.update(func() { s.applyFreeListen(gen, page, res, err) })
	}()
}

func (s *Shell) applyFreeListen(gen uint64, page uint32, res *FreeListenResult, err error) {
	if gen != s.freeListenGen {
		return
	}
	if page > 1 {
		s.freeListenLoading = false
	}
	if err != nil {
		log.Printf("ui: 免费听加载失败: %v", err)
		s.freeListenErr = s.briefReason(err)
		if page <= 1 {
			s.freeListenState = stateError
		}
		return
	}
	if res == nil {
		if page <= 1 {
			s.freeListenState = stateEmpty
		}
		return
	}
	rows := mapRows(res.Songs)
	if page <= 1 && len(rows) == 0 {
		s.freeListenState = stateEmpty
		return
	}
	s.freeListenRows = append(s.freeListenRows, rows...)
	s.freeListenPageNum = page
	s.freeListenHasMore = res.HasMore
	if res.CardTitle != "" {
		s.freeListenTitle = res.CardTitle
	}
	s.freeListenState = stateLoaded
}

func (s *Shell) loadMoreFreeListen() {
	if s.freeListenLoading || !s.freeListenHasMore || s.freeListenState != stateLoaded {
		return
	}
	s.loadFreeListenPage(s.freeListenPageNum + 1)
}

// freeListenPage 画免费听页：标题 + 播放全部/随机 + 可滚动歌曲列表（到底自动补页）。
func (s *Shell) freeListenPage(c *ui.Context) {
	t := c.Theme()
	if s.freeListenState == stateIdle {
		s.ensureFreeListen()
	}
	title := s.freeListenTitle
	if title == "" {
		title = "免费听"
	}
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		cloudyHeadingActions(c, title, "概念版免费听推荐流，跟着推着听", func() {
			if iconButton(c, iconRefresh, "刷新", "刷新免费听").Clicked() {
				s.reloadFreeListen()
			}
		})
		if s.freeListenState == stateLoaded && len(s.freeListenRows) > 0 {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				if pillButton(c, iconPlay, s.tr("播放全部"), t.Accent, t.AccentText).Clicked() {
					s.playRows(s.freeListenRows, 0)
				}
				if pillButton(c, iconModeShuffle, "随机播放", t.SurfaceHover, t.Text).Clicked() {
					s.playRows(shuffleRows(s.freeListenRows), 0)
				}
				ui.Text(c, fmt.Sprintf("已加载 %d 首", len(s.freeListenRows))).TextColor(t.TextMuted).FontSize(12)
			})
		}
		ui.Box(c).Fill().Grow(1).Children(func() {
			ui.Scroll(c).Absolute().Left(0).Top(0).Bottom(0).Right(-PageInset).
				TrackScroll(&s.freeListenScroll).Children(func() {
				ui.Column(c).FillWidth().Padding(0, PageInset, 0, 0).Gap(6).Children(func() {
					switch s.freeListenState {
					case stateIdle, stateLoading:
						cloudySkeletonRows(c, pageShimmer(c), 10)
						return
					}
					if stateView(c, s.freeListenState, s.freeListenErr,
						"还没有免费听推荐：稍后点刷新重试", stateViewText{
							errorMsg:    "免费听加载失败：" + s.freeListenErr,
							unavailable: "未接入免费听服务",
						}) {
						return
					}
					s.trackRows(c, t, &s.freeListenList, s.freeListenRows, true, selectionScopeRecent)
					if s.freeListenHasMore {
						label := "加载更多"
						if s.freeListenLoading {
							label = "加载中…"
						}
						if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
							s.loadMoreFreeListen()
						}
					} else if len(s.freeListenRows) > 0 {
						ui.Text(c, "已经到底了").TextColor(t.TextMuted).FontSize(12)
					}
				})
			})
		})
		// 滚到底部附近自动补页（滚动高度下一帧才更新，用上一帧偏移判断；
		// 错过时仍有「加载更多」按钮兜底）。
		if s.freeListenHasMore && !s.freeListenLoading && s.freeListenScroll.MaxY > 0 &&
			s.freeListenScroll.Y >= s.freeListenScroll.MaxY-160 {
			s.loadMoreFreeListen()
		}
	})
}

// ---------------- 首页概念推荐卡 ----------------

func (s *Shell) ensureDiscoveryCards() {
	if s.deps.DiscoveryCards == nil || s.discoveryCardsState != stateIdle {
		return
	}
	s.discoveryCardsGen++
	gen := s.discoveryCardsGen
	s.discoveryCardsState = stateLoading
	s.discoveryCardsErr = ""
	fetch := s.deps.DiscoveryCards
	go func() {
		cards, err := fetch(context.Background())
		s.update(func() { s.applyDiscoveryCards(gen, cards, err) })
	}()
}

func (s *Shell) applyDiscoveryCards(gen uint64, cards []DiscoveryCardView, err error) {
	if gen != s.discoveryCardsGen {
		return
	}
	if err != nil {
		log.Printf("ui: 概念推荐卡加载失败: %v", err)
		s.discoveryCardsState = stateError
		s.discoveryCardsErr = s.briefReason(err)
		return
	}
	if len(cards) == 0 {
		s.discoveryCardsState = stateEmpty
		return
	}
	s.discoveryCards = cards
	s.discoveryCardsState = stateLoaded
}

// homeDiscoveryCardsSection 画首页「概念推荐」区块；未接入时整块省略。
func (s *Shell) homeDiscoveryCardsSection(c *ui.Context, t *ui.Theme) {
	if s.deps.DiscoveryCards == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		cloudySectionTitle(c, "概念推荐")
		switch s.discoveryCardsState {
		case stateLoading, stateIdle:
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 2, "推荐卡加载中…")
			return
		}
		if stateView(c, s.discoveryCardsState, s.discoveryCardsErr,
			"暂时没有推荐卡：稍后点刷新重试", stateViewText{
				errorMsg:    "概念推荐加载失败：" + s.discoveryCardsErr,
				unavailable: "未接入概念推荐服务",
			}) {
			return
		}
		for i := range s.discoveryCards {
			s.discoveryCardBlock(c, t, s.discoveryCards[i])
		}
	})
}

// discoveryCardBlock 把一张概念卡画成：标题 + 「查看全部」+ 说明 + 分组胶囊 +
// 歌曲横排卡带。点歌曲卡播整卡队列，点分组/查看全部进对应曲目列表。
func (s *Shell) discoveryCardBlock(c *ui.Context, t *ui.Theme, card DiscoveryCardView) {
	rows := mapRows(card.Songs)
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			title := card.Title
			if title == "" {
				title = "推荐"
			}
			ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(t.Text).MaxLines(1)
			ui.Spacer(c).Grow(1)
			if len(rows) > 0 {
				if pillButton(c, nil, "查看全部", t.SurfaceHover, t.Text).Clicked() {
					s.openCardList(card)
				}
			}
		})
		if card.Description != "" {
			ui.Text(c, card.Description).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
		}
		if len(card.Groups) > 0 {
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for gi := range card.Groups {
					g := card.Groups[gi]
					label := g.Title
					if g.SongCount > 0 {
						label = fmt.Sprintf("%s · %d", g.Title, g.SongCount)
					}
					if label == "" {
						continue
					}
					idx := gi
					if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
						s.openCardGroupList(card, idx)
					}
				}
			})
		}
		if len(rows) == 0 {
			ui.Text(c, "这张推荐卡暂时没有歌曲").FontSize(12).TextColor(t.TextMuted)
			return
		}
		horizontalCards(c, min(len(rows), 8), 150, func(i int) {
			idx := i
			s.songCard(c, t, rows[i], 150, func() { s.playRows(rows, idx) })
		})
	})
}

// openCardList 把一张概念卡的歌曲作为曲目列表打开（复用曲目详情页与播放路径）。
func (s *Shell) openCardList(card DiscoveryCardView) {
	if len(card.Songs) == 0 {
		s.notice = "这张推荐卡暂时没有歌曲"
		return
	}
	title := card.Title
	if title == "" {
		title = "概念推荐"
	}
	_ = s.beginTracks("推荐", title, "概念推荐")
	s.tracksRows = mapRows(card.Songs)
	s.tracksState = stateLoaded
	s.tracksList = ui.ListState{}
}

// openCardGroupList 把概念卡的某个标签分组作为曲目列表打开。
func (s *Shell) openCardGroupList(card DiscoveryCardView, gi int) {
	if gi < 0 || gi >= len(card.Groups) {
		return
	}
	g := card.Groups[gi]
	if len(g.Songs) == 0 {
		s.notice = "这个分组暂时没有歌曲"
		return
	}
	title := g.Title
	if title == "" {
		title = "概念推荐"
	}
	_ = s.beginTracks("推荐", title, "概念推荐")
	s.tracksRows = mapRows(g.Songs)
	s.tracksState = stateLoaded
	s.tracksList = ui.ListState{}
}
