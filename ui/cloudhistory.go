package ui

// 云端播放历史（user_history）：最近播放页的第二个页签。
//
// 与本机历史的分工：本机（SQLite）只记这台机器上的播放；云端是账号维度，
// 换机器/重装后仍能看到（界面因此按「播放 N 次 · 时间」展示，本机没有次数）。
//
// 数据层是游标分页（bp）：首屏拉一页，点「加载更多」用上一页回显的游标续拉。
// 与其它页同一纪律：请求代号作废迟到响应；三态显式区分；未登录给登录引导。

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// CloudHistoryItem 是一条云端播放历史（services.CloudHistoryItem 的适配目标）。
type CloudHistoryItem struct {
	Song      domain.SearchSong
	PlayCount *uint64
	PlayedAt  time.Time
}

// CloudHistoryPage 是一页云端历史（services.CloudHistoryPage 的适配目标）。
type CloudHistoryPage struct {
	Items   []CloudHistoryItem
	Cursor  string
	HasMore bool
}

// ensureCloudHistory 只在第一次切到「云端」页签时加载。
func (s *Shell) ensureCloudHistory() {
	if !s.loggedIn || s.cloudHistoryState != stateIdle {
		return
	}
	s.loadCloudHistory("", false)
}

// loadCloudHistory 拉一页云端历史；appendRows=true 表示「加载更多」，用游标续拉。
func (s *Shell) loadCloudHistory(cursor string, appendRows bool) {
	s.cloudHistoryGen++
	gen := s.cloudHistoryGen
	s.cloudHistoryErr = ""
	s.cloudHistoryMoreErr = ""
	if s.deps.CloudHistory == nil {
		s.cloudHistoryState = stateUnavailable
		s.cloudHistoryErr = "未接入云端播放历史服务"
		return
	}
	if appendRows {
		s.cloudHistoryMore = true
	} else {
		s.cloudHistoryState = stateLoading
		s.cloudHistoryMore = false
		s.cloudHistoryRows = nil
		s.sel = shellSelection{}
		s.cloudHistoryList = ui.ListState{}
	}
	fetch := s.deps.CloudHistory
	go func() {
		page, err := fetch(context.Background(), cursor)
		s.update(func() { s.applyCloudHistory(gen, appendRows, page, err) })
	}()
}

func (s *Shell) applyCloudHistory(gen uint64, appendRows bool, page *CloudHistoryPage, err error) {
	if gen != s.cloudHistoryGen {
		return
	}
	if appendRows {
		s.cloudHistoryMore = false
		if err != nil {
			s.cloudHistoryMoreErr = s.briefReason(err)
			return
		}
		if page == nil || len(page.Items) == 0 {
			// 服务端没有更多了：收起按钮，不重复请求同一页。
			s.cloudHistoryHasMore = false
			return
		}
		s.cloudHistoryRows = append(s.cloudHistoryRows, page.Items...)
		s.cloudHistoryCursor = page.Cursor
		s.cloudHistoryHasMore = page.HasMore
		return
	}
	if err != nil {
		log.Printf("ui: 云端播放历史加载失败: %v", err)
		s.cloudHistoryState = stateError
		s.cloudHistoryErr = s.briefReason(err)
		return
	}
	if page == nil || len(page.Items) == 0 {
		s.cloudHistoryRows = nil
		s.cloudHistoryState = stateEmpty
		s.cloudHistoryCursor = ""
		s.cloudHistoryHasMore = false
		return
	}
	s.cloudHistoryRows = page.Items
	s.cloudHistoryCursor = page.Cursor
	s.cloudHistoryHasMore = page.HasMore
	s.cloudHistoryState = stateLoaded
	s.cloudHistoryList = ui.ListState{}
}

// cloudHistorySection 渲染「云端」页签内容。
func (s *Shell) cloudHistorySection(c *ui.Context, t *ui.Theme) {
	if !s.loggedIn {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "云端播放历史需要酷狗账号：扫码登录后可在任何机器看到账号的听歌记录。").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			if primaryButton(c, "扫码登录").Clicked() {
				s.openLogin()
			}
		})
		return
	}

	if s.cloudHistoryState == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "最近播放加载中")
		return
	}
	if stateView(c, s.cloudHistoryState, s.cloudHistoryErr,
		"云端还没有听歌记录：登录状态下听几首歌，稍后回来刷新") {
		return
	}

	now := time.Now()
	rows := make([]SearchRow, len(s.cloudHistoryRows))
	for i, item := range s.cloudHistoryRows {
		rows[i] = cloudHistoryRow(item, now)
	}
	s.selectionToolbar(c, t, selectionScopeRecent, len(rows), false)
	s.trackRows(c, t, &s.cloudHistoryList, rows, false, selectionScopeRecent)

	ui.Row(c).FillWidth().Gap(8).Children(func() {
		if s.cloudHistoryMoreErr != "" {
			ui.Text(c, "加载更多失败："+s.cloudHistoryMoreErr).TextColor(t.TextMuted).FontSize(CaptionSize)
		}
		if !s.cloudHistoryHasMore && !s.cloudHistoryMore {
			return
		}
		if s.cloudHistoryMore {
			ui.Text(c, "加载中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if pillButton(c, iconChevronDown, "加载更多", t.SurfaceHover, t.Text).Clicked() {
			s.loadCloudHistory(s.cloudHistoryCursor, true)
		}
	})
}

// cloudHistoryRow 把一条云端历史映射成曲目行；播放次数与时间放在行尾。
func cloudHistoryRow(item CloudHistoryItem, now time.Time) SearchRow {
	title := item.Song.Title
	if title == "" {
		title = "未知曲目"
	}
	artists := artistsOf(item.Song)
	if artists == "" {
		artists = "未知歌手"
	}
	trailing := formatPlayedAt(item.PlayedAt, now)
	if item.PlayCount != nil && *item.PlayCount > 0 {
		count := fmt.Sprintf("播放 %d 次", *item.PlayCount)
		if trailing != "" {
			trailing = count + " · " + trailing
		} else {
			trailing = count
		}
	}
	return SearchRow{
		Title:    title,
		Artists:  artists,
		Trailing: trailing,
		Song:     item.Song,
	}
}
