package ui

// 底部播放栏 + 队列抽屉。歌词面板见 lyrics.go。

import (
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/ui"
)

func (s *Shell) playerBar(c *ui.Context) {
	t := c.Theme()
	var pos, dur time.Duration
	if s.player != nil {
		pos = s.player.Position()
		dur = s.player.Duration()
	}
	w, _ := c.Size()
	// 三段等宽（中间随窗口增长）：左右各约 (w-60)/3.5，上限 320、下限 120。
	// 最小窗宽 640 时左右各约 166，仍放得下 56 封面 / 4 个图标按钮。
	sideW := float32(clampF((float64(w)-60)/3.5, 120, 320))

	ui.Row(c).FillWidth().Height(88).Padding(10, 14).Gap(10).
		Background(colorPlayer).Radius(CardRadius).
		Shadow(0, 2, 12, 0, colorPanelShadow).Children(func() {
		// ---- 左段：封面 + 曲名/歌手 ----
		ui.Row(c).Width(sideW).Height(56).Gap(10).Children(func() {
			s.coverElem(c, s.nowPlaying.CoverURL, 56, 56, CoverMedia)
			ui.Column(c).Grow(1).Gap(2).Justify(ui.Center).Children(func() {
				title := "未在播放"
				artist := "在搜索或歌单里点一首歌"
				artistColor := t.TextMuted
				if s.hasPlaying {
					title = songTitle(s.nowPlaying)
					artist = artistsOf(s.nowPlaying)
				}
				if s.playErr != "" {
					artist = s.playErr
					artistColor = t.Danger
				}
				ui.Text(c, title).Bold().MaxLines(1)
				ui.Text(c, artist).TextColor(artistColor).FontSize(CaptionSize).MaxLines(2).Wrap()
			})
		})

		// ---- 中段：上一首 / 播放暂停 / 下一首 + 进度 ----
		ui.Column(c).Grow(1).MinWidth(120).Gap(2).Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.Center).Gap(10).Children(func() {
				if iconButton(c, iconPrev, "上一首", "上一首").Clicked() {
					s.prevSong()
				}
				playIcon, playLabel, playTip := iconPlay, "播放", "播放"
				if s.player != nil && s.player.Playing() {
					playIcon, playLabel, playTip = iconPause, "暂停", "暂停"
				}
				if roundIconButton(c, playIcon, playLabel, playTip).Clicked() {
					s.togglePlay()
				}
				if iconButton(c, iconNext, "下一首", "下一首").Clicked() {
					s.nextSong()
				}
			})

			ui.Row(c).FillWidth().Gap(8).Children(func() {
				hi := dur.Seconds()
				if hi <= 0 {
					hi = 1
				}
				if !s.seeking {
					s.seekValue = clampF(float64(pos.Seconds()), 0, hi)
				}
				seek := ui.Slider(c, &s.seekValue, 0, hi).Grow(1).MaxWidth(480)
				if seek.Dragging() || seek.Changed() {
					s.seeking = true
				}
				if s.seeking && !seek.Dragging() {
					if s.player != nil && dur > 0 {
						s.player.Seek(time.Duration(s.seekValue * float64(time.Second)))
					}
					s.seeking = false
				}
				shown := pos
				if s.seeking {
					shown = time.Duration(s.seekValue * float64(time.Second))
				}
				ui.Text(c, formatDuration(shown)+" / "+formatDuration(dur)).
					TextColor(t.TextMuted).FontSize(CaptionSize)
			})
		})

		// ---- 右段：模式 / 队列 / 歌词 / 资料 + 音量 ----
		ui.Column(c).Width(sideW).Gap(2).Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.End).Gap(4).Children(func() {
				mode := s.currentPlayMode()
				modeLabel := "播放模式：" + playModeLabel(mode)
				if iconButton(c, playModeIcon(mode), modeLabel, playModeLabel(mode)+"（点击切换）").Clicked() {
					s.cyclePlayMode()
				}
				queueLen := 0
				if s.queue != nil {
					queueLen = s.queue.Len()
				}
				queueLabel := fmt.Sprintf("队列 (%d)", queueLen)
				if iconButton(c, iconQueue, queueLabel, fmt.Sprintf("播放队列 (%d)", queueLen)).Clicked() {
					s.queueOpen = !s.queueOpen
				}
				if iconButton(c, iconLyrics, "歌词", "显示歌词").Clicked() {
					s.toggleLyrics()
				}
				if iconButton(c, iconInfo, "资料", "歌曲资料").Clicked() {
					if s.hasPlaying {
						s.openSongInfo(s.nowPlaying)
					} else {
						s.notice = "先在搜索或歌单里播放一首歌，再看歌曲资料"
					}
				}
			})

			ui.Row(c).FillWidth().Gap(6).Justify(ui.End).Children(func() {
				ui.Icon(c, iconVolume).Size(14, 14).TextColor(t.TextMuted)
				vol := ui.Slider(c, &s.volume, 0, 1).Grow(1).MaxWidth(160)
				if vol.Changed() {
					s.volume = clampUnit(s.volume)
					if s.player != nil {
						s.player.SetVolume(s.volume)
					}
					s.volumeDirty = true
				}
				if s.volumeDirty && !vol.Dragging() {
					s.saveVolume()
				}
			})
		})
	})
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// saveVolume 把音量写入偏好；失败只记日志，不打断播放。
func (s *Shell) saveVolume() {
	s.volumeDirty = false
	save := s.deps.SaveVolume
	if save == nil {
		return
	}
	v := s.volume
	go func() {
		if err := save(v); err != nil {
			log.Printf("ui: 保存音量偏好失败: %v", err)
		}
	}()
}

func (s *Shell) queueDrawer(c *ui.Context) {
	t := c.Theme()
	w, h := c.Size()
	items := s.queue.Items()

	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.25)).
			OnClick(func() { s.queueOpen = false })

		ui.Column(c).Absolute().Right(0).Top(0).Width(320).Height(h).
			Padding(14).Gap(8).Background(colorElevated).Radius(CardRadius).
			Shadow(-6, 0, 20, 0, colorPanelShadow).
			Children(func() {
				ui.Row(c).FillWidth().Children(func() {
					ui.Text(c, fmt.Sprintf("播放队列 (%d)", len(items))).FontSize(SectionSize).Bold()
					ui.Spacer(c).Grow(1)
					if iconButton(c, iconClose, "关闭", "关闭队列").Clicked() {
						s.queueOpen = false
					}
				})

				if len(items) == 0 {
					ui.Text(c, "队列为空：搜索或打开歌单后点一首歌，就会出现在这里。").
						TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
					return
				}
				idx := s.queue.Index()
				ui.List(c, &s.queueList, len(items), func(i int) {
					song := items[i]
					j := i
					ui.Row(c).FillWidth().Background(rowBackground(t, i == idx)).
						Radius(ControlRadius).Children(func() {
						line := fmt.Sprintf("%d. %s  ·  %s", i+1, songTitle(song), artistsOf(song))
						if ui.Text(c, line).FillWidth().Padding(6, 8).RowClicked() {
							s.jumpQueue(j)
						}
					})
				}).Grow(1)
			})
	})
}
