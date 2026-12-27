package ui

// item5：歌曲资料页「音乐指数与趋势」区块。
// 数据来自 song_exponent + song_exponent_trend（services.SongFootprintService）。

import (
	"context"
	"fmt"
	"log"

	"github.com/egoist/mygo/ui"
)

const songExponentTrendDays = 90

// ensureSongExponent 在当前曲目变化时拉一次指数/趋势（懒加载，每帧调用）。
func (s *Shell) ensureSongExponent() {
	mixID := s.songInfoSongID
	if mixID == 0 || s.songExpFor == mixID {
		return
	}
	s.songExpFor = mixID
	s.songExpView = nil
	if s.deps.SongExponent == nil {
		s.songExpState = stateUnavailable
		s.songExpErr = "未接入音乐指数服务"
		return
	}
	s.songExpGen++
	gen := s.songExpGen
	s.songExpState = stateLoading
	s.songExpErr = ""
	fetch := s.deps.SongExponent
	go func() {
		view, err := fetch(context.Background(), mixID)
		s.update(func() { s.applySongExponent(gen, view, err) })
	}()
}

func (s *Shell) applySongExponent(gen uint64, view *SongExponentView, err error) {
	if gen != s.songExpGen {
		return
	}
	if err != nil {
		log.Printf("ui: 音乐指数加载失败: %v", err)
		s.songExpState = stateError
		s.songExpErr = s.briefReason(err)
		return
	}
	if view == nil || (view.IndexText == "" && view.Rank == nil && len(view.Points) == 0) {
		s.songExpState = stateEmpty
		s.songExpErr = ""
		return
	}
	s.songExpView = view
	s.songExpState = stateLoaded
}

// songExponentSection 画「音乐指数 + 趋势」；未接入时整块省略，三态齐全。
func (s *Shell) songExponentSection(c *ui.Context, t *ui.Theme) {
	if s.deps.SongExponent == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "音乐指数")
		switch s.songExpState {
		case stateLoading, stateIdle:
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 3, "音乐指数加载中…")
			return
		}
		if stateView(c, s.songExpState, s.songExpErr,
			"这首歌暂无音乐指数（可能尚未上榜或被服务端省略）", stateViewText{
				loading:     "音乐指数加载中…",
				errorMsg:    "音乐指数加载失败：" + s.songExpErr,
				unavailable: s.songExpErr,
			}) {
			return
		}
		v := s.songExpView
		if v == nil {
			return
		}
		cloudyCard(c, func() {
			first := true
			row := func(label, value string) {
				if value == "" {
					return
				}
				cloudyInfoRow(c, label, value, first)
				first = false
			}
			row("指数", v.IndexText)
			if v.IndexChange != "" {
				row("较昨日", v.IndexChange)
			}
			if v.Rank != nil {
				row("排名", fmt.Sprintf("第 %d 名", *v.Rank))
			}
			if v.RankChange != "" {
				row("排名变化", v.RankChange)
			}
			if v.Listeners != nil {
				row("听众", fmt.Sprintf("%d", *v.Listeners))
			}
		})
		if len(v.Points) > 0 {
			days := v.Days
			if days == 0 {
				days = songExponentTrendDays
			}
			cloudySectionTitle(c, fmt.Sprintf("指数趋势 · 近 %d 天", days))
			cloudyCard(c, func() {
				for _, p := range v.Points {
					ui.Text(c, fmt.Sprintf("%s   %.1f", p.Label, p.Value)).
						FontSize(13).TextColor(t.TextMuted).Padding(6, 0)
				}
			})
		}
	})
}
