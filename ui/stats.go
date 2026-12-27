package ui

// 「听歌统计」页：本机 SQLite 播放历史的聚合视图。
//
// 数据来自 services.StatsService.Overview（周/全部两个窗口 + 最近活动），
// 本页只负责展示与页签切换。三态纪律同其它页：加载骨架 / 空态写原因+下一步 /
// 错误只给简要原因；未接线时显示「未接入」。
//
// 智能分类（曲风/年代等）本仓库没有相应后端，暂不做；页头副标题如实说明。

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/ui"
)

// statsTopLimit 是每个榜单读取的条数。
const statsTopLimit = 10

// statsRecentLimit 是「最近活动」读取的历史窗口（去重前）。
const statsRecentLimit = 30

func (s *Shell) ensureStats() {
	if s.statsState == stateIdle {
		s.loadStats()
	}
}

// loadStats 进入加载态并异步读取统计。
func (s *Shell) loadStats() {
	s.statsGen++
	gen := s.statsGen
	s.statsErr = ""
	if s.deps.Stats == nil {
		s.statsState = stateUnavailable
		s.statsErr = "未接入听歌统计服务"
		return
	}
	s.statsState = stateLoading
	fetch := s.deps.Stats
	go func() {
		ov, err := fetch(context.Background())
		s.update(func() { s.applyStats(gen, ov, err) })
	}()
}

func (s *Shell) applyStats(gen uint64, ov *StatsOverview, err error) {
	if gen != s.statsGen {
		return
	}
	if err != nil {
		log.Printf("ui: 听歌统计加载失败: %v", err)
		s.statsState = stateError
		s.statsErr = s.briefReason(err)
		return
	}
	s.statsData = ov
	if ov == nil || (ov.Week.TotalPlays == 0 && ov.All.TotalPlays == 0) {
		s.statsState = stateEmpty
		s.statsErr = ""
		return
	}
	s.statsState = stateLoaded
}

func (s *Shell) statsPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, s.tr("听歌统计"), s.tr("本机播放次数与时长（智能分类暂未开放）"), func() {
			share := iconButton(c, iconShare, s.tr("分享统计"), s.tr("分享统计"))
			if share.Clicked() {
				b := share.Bounds()
				s.openCloudyMenu(b.X, b.Y+b.H+4, s.statsShareMenuItems())
			}
		}, func() {
			if iconButton(c, iconRefresh, s.tr("刷新"), s.tr("刷新听歌统计")).Clicked() {
				s.loadStats()
			}
		})
		pageScroll(c, 24, func() {
			if s.statsState == stateLoading {
				cloudySkeletonRowsLabeled(c, pageShimmer(c), 10, "听歌统计加载中")
				return
			}
			if stateView(c, s.statsState, s.statsErr,
				"还没有播放统计：去搜索或首页听几首歌") {
				return
			}
			ov := s.statsData
			if ov == nil {
				return
			}

			cloudySegmented(c, &s.statsTab, "本周", "全部")
			win := statsWindowFor(ov, s.statsTab)
			ui.Text(c, statRangeLabel(win)).TextColor(t.TextMuted).FontSize(CaptionSize)

			// 概览两卡：次数 + 时长。
			ui.Row(c).FillWidth().Gap(12).Children(func() {
				statSummaryCard(c, t, "播放次数", fmt.Sprintf("%d 次", win.TotalPlays))
				statSummaryCard(c, t, "听歌时长", formatListenDuration(win.TotalListenedMS))
			})

			s.statEntriesSection(c, t, "最常听歌曲", win.TopSongs, "首")
			s.statEntriesSection(c, t, "最常听歌手", win.TopArtists, "位")
			s.statEntriesSection(c, t, "最常听专辑", win.TopAlbums, "张")
			s.statsRecentSection(c, t, ov.Recent)
		})
	})
}

// statSummaryCard 画一张概览卡（标题 + 大数字）。
func statSummaryCard(c *ui.Context, t *ui.Theme, label, value string) {
	card := ui.Column(c).Grow(1).Gap(4).Padding(14, 16).Radius(CardRadius).
		Background(t.Surface)
	card.Children(func() {
		ui.Text(c, label).TextColor(t.TextMuted).FontSize(CaptionSize)
		ui.Text(c, value).FontSize(22).FontWeight(700)
	})
}

// statEntriesSection 画一个榜单区块：标题 + 前 N 行；空榜单给一句提示。
func (s *Shell) statEntriesSection(c *ui.Context, t *ui.Theme, title string, entries []StatEntry, unit string) {
	cloudySectionTitle(c, title)
	if len(entries) == 0 {
		ui.Text(c, "这个时间段还没有播放记录").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		for i := range entries {
			rank := i + 1
			e := entries[i]
			ui.Row(c).FillWidth().Gap(10).Padding(4, 6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", rank)).Width(22).TextColor(t.TextMuted).FontSize(CaptionSize)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, e.Title).FontSize(BodySize).MaxLines(1)
					if e.Subtitle != "" {
						ui.Text(c, e.Subtitle).TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1)
					}
				})
				ui.Text(c, fmt.Sprintf("%d 次", e.PlayCount)).TextColor(t.TextMuted).FontSize(CaptionSize)
			})
		}
	})
}

// statsRecentSection 画「最近活动」：最近播放的歌（复用相对时间渲染）。
func (s *Shell) statsRecentSection(c *ui.Context, t *ui.Theme, recent []RecentPlayRow) {
	cloudySectionTitle(c, "最近活动")
	if len(recent) == 0 {
		ui.Text(c, "还没有最近的播放记录").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	if len(recent) > 8 {
		recent = recent[:8]
	}
	now := time.Now()
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		for i := range recent {
			rp := recent[i]
			title := rp.Song.Title
			if !rp.HasMeta || title == "" {
				title = "未知曲目"
			}
			artist := artistsOf(rp.Song)
			if artist == "" {
				artist = "未知歌手"
			}
			ui.Row(c).FillWidth().Gap(10).Padding(4, 6).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, title).FontSize(BodySize).MaxLines(1)
					ui.Text(c, artist).TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1)
				})
				ui.Text(c, formatPlayedAt(rp.PlayedAt, now)).TextColor(t.TextMuted).FontSize(CaptionSize)
			})
		}
	})
}

// statRangeLabel 返回窗口的日期范围文案：本周显示起止/起点，全部显示「全部时间」。
func statRangeLabel(w StatsWindow) string {
	if w.Since.IsZero() {
		return "全部时间"
	}
	return "自 " + w.Since.Local().Format("2006-01-02") + " 起"
}

// formatListenDuration 把毫秒渲染成「X 小时 Y 分」/「N 分钟」。
func formatListenDuration(ms int64) string {
	if ms <= 0 {
		return "0 分钟"
	}
	totalMin := ms / 60000
	if totalMin < 1 {
		return "< 1 分钟"
	}
	h := totalMin / 60
	m := totalMin % 60
	if h > 0 {
		if m > 0 {
			return fmt.Sprintf("%d 小时 %d 分", h, m)
		}
		return fmt.Sprintf("%d 小时", h)
	}
	return fmt.Sprintf("%d 分钟", m)
}
