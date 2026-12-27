package ui

// 最近播放页：读 SQLite 播放历史 → 服务层已按 SongID 去重并关联元数据 →
// 复用 trackRows 渲染（五路共用同一份行渲染/点播路径，不另造第六份）。
//
// 三态纪律（LESSON.md §五）：loading / empty / error 显式区分；空态写原因 +
// 下一步，不写「暂无数据」。元数据缺失的条目由服务层标记 HasMeta=false，
// 这里显示占位「未知曲目」，不让整页失败。
//
// 时间显示：统一用相对时间（刚刚 / N 分钟前 / N 小时前 / N 天前），超过 7 天
// 回落绝对日期 YYYY-MM-DD，保证久远记录仍可读。

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/ui"
)

// recentPlayLimit 是「最近播放」页一次读取的历史窗口大小（去重前）。
const recentPlayLimit = 50

// ensureRecent 只在第一次进入最近播放页时触发加载；之后由 navigate 主动刷新。
func (s *Shell) ensureRecent() {
	if s.recentState == stateIdle {
		s.loadRecent()
	}
}

// loadRecent 进入加载态并异步读取最近播放。
func (s *Shell) loadRecent() {
	s.recentGen++
	gen := s.recentGen
	s.recentErr = ""
	s.recentClearConfirm = false
	s.sel = shellSelection{}
	if s.deps.RecentPlays == nil {
		s.recentState = stateUnavailable
		s.recentErr = "未接入最近播放服务"
		return
	}
	s.recentState = stateLoading
	fetch := s.deps.RecentPlays
	go func() {
		rows, err := fetch(context.Background(), recentPlayLimit)
		s.update(func() { s.applyRecent(gen, rows, err) })
	}()
}

func (s *Shell) applyRecent(gen uint64, rows []RecentPlayRow, err error) {
	if gen != s.recentGen {
		return
	}
	if err != nil {
		log.Printf("ui: 最近播放加载失败: %v", err)
		s.recentState = stateError
		s.recentErr = s.briefReason(err)
		return
	}
	if len(rows) == 0 {
		s.recentState = stateEmpty
		s.recentErr = ""
		s.recentRows = nil
		return
	}
	s.recentRows = rows
	s.recentState = stateLoaded
	s.recentList = ui.ListState{}
	s.recentClearConfirm = false
}

// requestClearHistory 把「清空历史」切到二次确认态（不直接清空）。
func (s *Shell) requestClearHistory() {
	s.recentClearConfirm = true
	s.refresh()
}

// cancelClearHistory 取消清空。
func (s *Shell) cancelClearHistory() {
	s.recentClearConfirm = false
	s.refresh()
}

// clearHistory 在二次确认后真正清空播放历史。清空是写操作，放后台执行；
// 成功后直接进入空态，不重新查询（历史已被删除）。
func (s *Shell) clearHistory() {
	s.recentClearConfirm = false
	if s.deps.ClearPlayHistory == nil {
		s.notice = "未接入最近播放服务"
		s.refresh()
		return
	}
	s.recentGen++ // 作废在途的加载请求，避免旧结果覆盖清空后的空态
	gen := s.recentGen
	s.recentErr = ""
	s.recentState = stateLoading
	clear := s.deps.ClearPlayHistory
	go func() {
		err := clear()
		s.update(func() { s.applyClear(gen, err) })
	}()
}

func (s *Shell) applyClear(gen uint64, err error) {
	if gen != s.recentGen {
		return
	}
	if err != nil {
		log.Printf("ui: 清空播放历史失败: %v", err)
		s.recentState = stateError
		s.recentErr = s.briefReason(err)
		s.refresh()
		return
	}
	s.recentRows = nil
	s.recentState = stateEmpty
	s.recentErr = ""
	s.recentList = ui.ListState{}
	s.refresh()
}

func (s *Shell) recentPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "最近播放", "本机与云端播放记录", func() {
			rows := len(s.recentRows)
			if s.recentTab == 1 {
				rows = len(s.cloudHistoryRows)
			}
			if rows > 0 && !s.selectionActiveFor(selectionScopeRecent) {
				if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
					s.beginSelection(selectionScopeRecent)
				}
			}
			// 「清空历史」只清本机 SQLite；云端历史是账号数据，不提供清空入口。
			if s.recentTab == 0 && s.recentState == stateLoaded && !s.recentClearConfirm {
				if iconButton(c, iconTrash, "清空历史", "清空本机播放历史").Clicked() {
					s.requestClearHistory()
				}
			}
		})
		if s.recentClearConfirm && s.recentTab == 0 {
			s.clearHistoryConfirm(c, t)
		}

		if cloudySegmented(c, &s.recentTab, "本机", "云端") {
			// 两个页签共用 selectionScopeRecent：切页签时清空，避免把本机
			// 历史的下标映射到云端列表（反之亦然）。
			s.sel = shellSelection{}
			if s.recentTab == 1 {
				s.ensureCloudHistory()
			}
		}
		if s.recentTab == 1 {
			s.cloudHistorySection(c, t)
			return
		}

		if s.recentState == stateLoading {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "最近播放加载中")
			return
		}
		if stateView(c, s.recentState, s.recentErr,
			"还没有播放记录：去搜索或首页听一首") {
			return
		}

		now := time.Now()
		rows := make([]SearchRow, len(s.recentRows))
		for i, rp := range s.recentRows {
			rows[i] = recentSearchRow(rp, now)
		}
		s.selectionToolbar(c, t, selectionScopeRecent, len(rows), false)
		s.trackRows(c, t, &s.recentList, rows, false, selectionScopeRecent)
	})
}

// clearHistoryConfirm 渲染清空的二次确认行；确认后才真正清空。
func (s *Shell) clearHistoryConfirm(c *ui.Context, t *ui.Theme) {
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "确认清空全部播放历史？").TextColor(t.TextMuted).FontSize(CaptionSize).Grow(1)
		if dangerButton(c, "确认清空").Clicked() {
			s.clearHistory()
		}
		if pillButton(c, nil, "取消", t.SurfaceHover, t.Text).Clicked() {
			s.cancelClearHistory()
		}
	})
}

// recentSearchRow 把一条最近播放映射成可复用的曲目行；元数据缺失时显示占位。
func recentSearchRow(rp RecentPlayRow, now time.Time) SearchRow {
	title := rp.Song.Title
	artists := artistsOf(rp.Song)
	if !rp.HasMeta || title == "" {
		title = "未知曲目"
	}
	if artists == "" {
		artists = "未知歌手"
	}
	return SearchRow{
		Title:    title,
		Artists:  artists,
		Trailing: formatPlayedAt(rp.PlayedAt, now),
		Song:     rp.Song,
	}
}

// formatPlayedAt 把播放时间渲染成相对时间；超过 7 天回落绝对日期。
// 未来时间（时钟回拨）按「刚刚」处理，不显示负数。
func formatPlayedAt(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d/time.Hour))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d/(24*time.Hour)))
	default:
		return t.Local().Format("2006-01-02")
	}
}
