package ui

// 概念听歌排行 / 云历史页（t6b item1）。数据来自 youth_listen_rank /
// youth_listen_rank_total / youth_playhistory_get。
//
// 三态纪律：loading / empty / error / unavailable 显式区分；未登录先给登录
// 引导；排行歌曲可直接播放（走 deps.Play）；云历史游标分页「加载更多」。

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// ensureListenRank 进入页面时按需加载排行；未登录时清空（渲染给登录引导）。
func (s *Shell) ensureListenRank() {
	if !s.loggedIn {
		s.youthRank = nil
		s.youthRankState = stateIdle
		return
	}
	if s.youthRankState != stateIdle {
		return
	}
	s.loadListenRank()
}

// loadListenRank 按当前 kind 重载排行。
func (s *Shell) loadListenRank() {
	s.youthRankGen++
	gen := s.youthRankGen
	s.youthRankErr = ""
	if s.deps.ListenRank == nil {
		s.youthRank = nil
		s.youthRankState = stateUnavailable
		s.youthRankErr = "未接入听歌排行服务"
		return
	}
	s.youthRankState = stateLoading
	kind := uint32(s.youthKind)
	fetch := s.deps.ListenRank
	go func() {
		view, err := fetch(context.Background(), kind)
		s.update(func() { s.applyListenRank(gen, view, err) })
	}()
}

func (s *Shell) applyListenRank(gen uint64, view *ListenRankView, err error) {
	if gen != s.youthRankGen {
		return
	}
	if err != nil {
		log.Printf("ui: 听歌排行加载失败: %v", err)
		s.youthRank = nil
		s.youthRankState = stateError
		s.youthRankErr = s.briefReason(err)
		return
	}
	if view == nil || len(view.Songs) == 0 {
		s.youthRank = view
		s.youthRankState = stateEmpty
		return
	}
	s.youthRank = view
	s.youthRankList = ui.ListState{}
	s.youthRankState = stateLoaded
}

// ensureYouthHistory 只在第一次切到「云历史」页签时加载。
func (s *Shell) ensureYouthHistory() {
	if !s.loggedIn || s.youthHistoryState != stateIdle {
		return
	}
	s.loadYouthHistory("", false)
}

func (s *Shell) loadYouthHistory(cursor string, appendRows bool) {
	s.youthHistoryGen++
	gen := s.youthHistoryGen
	s.youthHistoryErr = ""
	s.youthHistoryMoreErr = ""
	if s.deps.YouthPlayHistory == nil {
		s.youthHistoryState = stateUnavailable
		s.youthHistoryErr = "未接入云历史服务"
		return
	}
	if appendRows {
		s.youthHistoryMore = true
	} else {
		s.youthHistoryState = stateLoading
		s.youthHistory = nil
		s.youthHistoryList = ui.ListState{}
	}
	fetch := s.deps.YouthPlayHistory
	go func() {
		page, err := fetch(context.Background(), cursor)
		s.update(func() { s.applyYouthHistory(gen, appendRows, page, err) })
	}()
}

func (s *Shell) applyYouthHistory(gen uint64, appendRows bool, page *YouthHistoryPage, err error) {
	if gen != s.youthHistoryGen {
		return
	}
	if appendRows {
		s.youthHistoryMore = false
		if err != nil {
			s.youthHistoryMoreErr = s.briefReason(err)
			return
		}
		if page == nil || len(page.Items) == 0 {
			s.youthHistoryHasMore = false
			return
		}
		if s.youthHistory == nil {
			s.youthHistory = &YouthHistoryPage{}
		}
		s.youthHistory.Items = append(s.youthHistory.Items, page.Items...)
		s.youthHistory.Cursor = page.Cursor
		s.youthHistoryHasMore = page.HasMore
		return
	}
	if err != nil {
		log.Printf("ui: 云历史加载失败: %v", err)
		s.youthHistory = nil
		s.youthHistoryState = stateError
		s.youthHistoryErr = s.briefReason(err)
		return
	}
	if page == nil || len(page.Items) == 0 {
		s.youthHistory = nil
		s.youthHistoryState = stateEmpty
		s.youthHistoryCursor = ""
		s.youthHistoryHasMore = false
		return
	}
	s.youthHistory = page
	s.youthHistoryCursor = page.Cursor
	s.youthHistoryHasMore = page.HasMore
	s.youthHistoryState = stateLoaded
	s.youthHistoryList = ui.ListState{}
}

func (s *Shell) listenRankPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "听歌排行", "本周 / 全部的播放排行与云端听歌历史", func() {
			if s.loggedIn {
				if iconButton(c, iconRefresh, "刷新", "刷新听歌排行").Clicked() {
					if s.youthTab == 0 {
						s.loadListenRank()
					} else {
						s.loadYouthHistory("", false)
					}
				}
			}
		})

		if !s.loggedIn {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "听歌排行与云历史需要酷狗账号：扫码登录后这里会显示你的播放排行与云端记录。").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		ui.Row(c).FillWidth().Children(func() {
			if cloudySegmentedNamed(c, "听歌排行页签", &s.youthTab, "听歌排行", "云历史") {
				if s.youthTab == 1 {
					s.ensureYouthHistory()
				}
			}
		})
		if s.youthTab == 0 {
			s.listenRankSection(c, t)
		} else {
			s.youthHistorySection(c, t)
		}
	})
}

func (s *Shell) listenRankSection(c *ui.Context, t *ui.Theme) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		if cloudySegmentedNamed(c, "听歌排行类型", &s.youthKind, "本周", "全部") {
			s.loadListenRank()
		}
		if s.youthRank != nil {
			ui.Text(c, rankTotalsLine(s.youthRank)).TextColor(t.TextMuted).FontSize(CaptionSize).Grow(1)
		}
	})
	if s.youthRankState == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "听歌排行加载中…")
		return
	}
	if stateView(c, s.youthRankState, s.youthRankErr, "这个时间范围还没有听歌排行", stateViewText{
		loading:     "听歌排行加载中…",
		errorMsg:    "听歌排行加载失败：" + s.youthRankErr + "。可点「刷新」重试",
		unavailable: s.youthRankErr,
		idle:        "尚未加载：可点「刷新」开始",
	}) {
		return
	}
	rows := mapRows(s.youthRank.Songs)
	s.trackRows(c, t, &s.youthRankList, rows, true, selectionScopeRecent)
}

func (s *Shell) youthHistorySection(c *ui.Context, t *ui.Theme) {
	if s.youthHistoryState == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "云历史加载中…")
		return
	}
	if stateView(c, s.youthHistoryState, s.youthHistoryErr, "云端还没有听歌记录：听几首歌，稍后回来刷新", stateViewText{
		loading:     "云历史加载中…",
		errorMsg:    "云历史加载失败：" + s.youthHistoryErr + "。可点「刷新」重试",
		unavailable: s.youthHistoryErr,
		idle:        "尚未加载：可点「刷新」开始",
	}) {
		return
	}
	now := time.Now()
	rows := make([]SearchRow, len(s.youthHistory.Items))
	for i, item := range s.youthHistory.Items {
		rows[i] = youthHistoryRow(item, now)
	}
	s.trackRows(c, t, &s.youthHistoryList, rows, false, selectionScopeRecent)
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		if s.youthHistoryMoreErr != "" {
			ui.Text(c, "加载更多失败："+s.youthHistoryMoreErr).TextColor(t.TextMuted).FontSize(CaptionSize)
		}
		if !s.youthHistoryHasMore && !s.youthHistoryMore {
			return
		}
		if s.youthHistoryMore {
			ui.Text(c, "加载中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if pillButton(c, iconChevronDown, "加载更多", t.SurfaceHover, t.Text).Clicked() {
			s.loadYouthHistory(s.youthHistoryCursor, true)
		}
	})
}

// rankTotalsLine 拼累计/本周/全部。
func rankTotalsLine(v *ListenRankView) string {
	parts := make([]string, 0, 3)
	if v.ListenTotal != nil {
		parts = append(parts, fmt.Sprintf("累计 %d", *v.ListenTotal))
	}
	if v.TotalWeek != nil {
		parts = append(parts, fmt.Sprintf("本周 %d", *v.TotalWeek))
	}
	if v.TotalHistory != nil {
		parts = append(parts, fmt.Sprintf("全部 %d", *v.TotalHistory))
	}
	if len(parts) == 0 {
		return ""
	}
	return joinWithMiddleDot(parts)
}

func joinWithMiddleDot(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " · "
		}
		out += p
	}
	return out
}

// youthHistoryRow 映射一条云历史到曲目行（播放次数 + 相对时间）。
func youthHistoryRow(item YouthHistoryItem, now time.Time) SearchRow {
	row := mapRows([]domain.SearchSong{item.Song})[0]
	trailing := formatPlayedAt(item.PlayedAt, now)
	if item.PlayCount != nil && *item.PlayCount > 0 {
		count := fmt.Sprintf("播放 %d 次", *item.PlayCount)
		if trailing != "" {
			trailing = count + " · " + trailing
		} else {
			trailing = count
		}
	}
	row.Trailing = trailing
	return row
}
