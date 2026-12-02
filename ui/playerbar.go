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
	// 三段布局对齐上游 Shell/PlayerBar.qml:37：左右各 sideWidth（min120/max320，
	// (w-60)/3.5），中段随窗口增长；外边距左右 18、上下 10，段间距 12。
	sideW := float32(clampF((float64(w)-60)/3.5, 120, 320))

	ui.Row(c).FillWidth().Height(88).Padding(10, 18).Gap(12).
		Background(colorPlayer).Radius(CardRadius).
		Shadow(0, 2, 12, 0, colorPanelShadow).Children(func() {
		// ---- 左段：封面 56 + 单行「标题 - 歌手」----
		// 整段可点：打开全屏播放页（S17 试点）。标题本身不吞点击，
		// 命中链把整块交给 Row，然后才轮到外壳的其它区域。
		// 上游 PlayerSongText.qml 是单行：标题 14 bold、" - " 分隔、歌手 13 secondary。
		ui.Row(c).Width(sideW).Height(56).Gap(12).
			Label("打开播放页").Tooltip("打开播放页").
			OnClick(func() { s.openStage() }).Children(func() {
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
				ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, title).FontSize(BodySize).Bold().MaxLines(1)
					if artist != "" {
						ui.Text(c, "-").FontSize(13).TextColor(t.TextMuted)
						ui.Text(c, artist).FontSize(13).TextColor(artistColor).MaxLines(1).Grow(1)
					}
				})
			})
		})

		// ---- 中段：上一首 / 播放暂停（40 圆形 accent）/ 下一首 + 两侧时间进度 ----
		ui.Column(c).Grow(1).MinWidth(150).Gap(6).Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
				if playerTransportButton(c, iconPrev, "上一首", "上一首").Clicked() {
					s.prevSong()
				}
				playIcon, playLabel, playTip := iconPlay, "播放", "播放"
				if s.player != nil && s.player.Playing() {
					playIcon, playLabel, playTip = iconPause, "暂停", "暂停"
				}
				if playerRoundButton(c, playIcon, playLabel, playTip).Clicked() {
					s.togglePlay()
				}
				if playerTransportButton(c, iconNext, "下一首", "下一首").Clicked() {
					s.nextSong()
				}
			})

			// 进度：左当前时间 / 滑杆 / 右总时长（上游 PlaybackProgress.qml: 36 宽时间、
			// 间距 12、10 号 medium 次要色；滑杆总宽受 480 上限约束）。
			ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(12).Children(func() {
				hi := dur.Seconds()
				if hi <= 0 {
					hi = 1
				}
				if !s.seeking {
					s.seekValue = clampF(float64(pos.Seconds()), 0, hi)
				}
				shown := pos
				if s.seeking {
					shown = time.Duration(s.seekValue * float64(time.Second))
				}
				ui.Text(c, formatClock(shown)).Width(36).TextAlign(ui.End).
					TextColor(t.TextMuted).FontSize(10)
				seek := ui.Slider(c, &s.seekValue, 0, hi).Grow(1).MaxWidth(360)
				if seek.Dragging() || seek.Changed() {
					s.seeking = true
				}
				if s.seeking && !seek.Dragging() {
					if s.player != nil && dur > 0 {
						s.player.Seek(time.Duration(s.seekValue * float64(time.Second)))
					}
					s.seeking = false
				}
				ui.Text(c, formatClock(dur)).Width(36).
					TextColor(t.TextMuted).FontSize(10)
			})
		})

		// ---- 右段：模式 / 队列 / 歌词 / 资料（36 按钮）+ 音量 ----
		ui.Column(c).Width(sideW).Gap(2).Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.End).AlignItems(ui.Center).Gap(4).Children(func() {
				mode := s.currentPlayMode()
				modeLabel := "播放模式：" + playModeLabel(mode)
				if playerIconButton(c, playModeIcon(mode), modeLabel, playModeLabel(mode)+"（点击切换）").Clicked() {
					s.cyclePlayMode()
				}
				queueLen := 0
				if s.queue != nil {
					queueLen = s.queue.Len()
				}
				queueLabel := fmt.Sprintf("队列 (%d)", queueLen)
				if playerIconButton(c, iconQueue, queueLabel, fmt.Sprintf("播放队列 (%d)", queueLen)).Clicked() {
					s.queueOpen = !s.queueOpen
				}
				if playerIconButton(c, iconLyrics, "歌词", "显示歌词").Clicked() {
					s.toggleLyrics()
				}
				if playerIconButton(c, iconInfo, "资料", "歌曲资料").Clicked() {
					if s.hasPlaying {
						s.openSongInfo(s.nowPlaying)
					} else {
						s.notice = "先在搜索或歌单里播放一首歌，再看歌曲资料"
					}
				}
			})

			ui.Row(c).FillWidth().Gap(6).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconVolume).Size(14, 14).TextColor(t.TextMuted)
				vol := ui.Slider(c, &s.volume, 0, 1).Grow(1).MaxWidth(120)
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

// formatClock 是播放栏时间格式：mm:ss（上游 PlaybackProgress.qml time() 的两位补零）。
func formatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

// playerTransportButton 是播放栏上一首/下一首：34×34 圆形 hover，图标 18。
func playerTransportButton(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Width(34).Height(34).Radius(17).Padding(0).Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	if b.Hovered() {
		b = b.Background(t.Surface)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(18, 18)
	})
}

// playerRoundButton 是播放栏主播放键：40 圆形 accent 底 + 白色图标（上游 center strip 高 40）。
func playerRoundButton(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Width(40).Height(40).Radius(20).Padding(0).
		Background(t.Accent).Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(18, 18).TextColor(t.AccentText)
	})
}

// playerIconButton 是播放栏右侧动作：36×36、图标 20、hover 淡底（上游 right strip 36）。
func playerIconButton(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Width(36).Height(36).Padding(0).Radius(ControlRadius).Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	if b.Hovered() {
		b = b.Background(t.Surface)
	}
	color := t.TextMuted
	if b.Hovered() {
		color = t.Text
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(20, 20).TextColor(color)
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
