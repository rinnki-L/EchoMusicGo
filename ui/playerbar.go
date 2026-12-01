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
	narrow := w < 780

	ui.Row(c).FillWidth().Height(72).Padding(10, 14).Gap(10).
		Background(colorPlayer).Radius(CardRadius).
		Shadow(0, 2, 12, 0, colorPanelShadow).Children(func() {
		cover := s.nowPlaying.CoverURL
		s.coverElem(c, cover, 48, 48, MediaRadius)

		titleW := float32(150)
		if narrow {
			titleW = 100
		}
		ui.Column(c).Width(titleW).Gap(2).Children(func() {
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

		prevLabel, nextLabel := "上一首", "下一首"
		if narrow {
			prevLabel, nextLabel = "⏮", "⏭"
		}
		if ui.Button(c, prevLabel).Clicked() {
			s.prevSong()
		}
		playLabel := "播放"
		if s.player != nil && s.player.Playing() {
			playLabel = "暂停"
		}
		if ui.PrimaryButton(c, playLabel).Clicked() {
			s.togglePlay()
		}
		if ui.Button(c, nextLabel).Clicked() {
			s.nextSong()
		}
		// 播放模式按钮：点击循环切换四种模式，按钮上直接写模式名（不引图标资源）。
		mode := s.currentPlayMode()
		modeLabel := "模式：" + playModeLabel(mode)
		if narrow {
			modeLabel = playModeLabel(mode)
		}
		if ui.Button(c, modeLabel).Label("播放模式：" + playModeLabel(mode)).Clicked() {
			s.cyclePlayMode()
		}

		ui.Column(c).Grow(1).Gap(2).MinWidth(40).Children(func() {
			hi := dur.Seconds()
			if hi <= 0 {
				hi = 1
			}
			if !s.seeking {
				s.seekValue = clampF(float64(pos.Seconds()), 0, hi)
			}
			seek := ui.Slider(c, &s.seekValue, 0, hi).FillWidth()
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

		queueLen := 0
		if s.queue != nil {
			queueLen = s.queue.Len()
		}
		queueLabel := fmt.Sprintf("队列 (%d)", queueLen)
		if narrow {
			queueLabel = fmt.Sprintf("队列 %d", queueLen)
		}
		if ui.Button(c, queueLabel).Clicked() {
			s.queueOpen = !s.queueOpen
		}
		if ui.Button(c, "歌词").Clicked() {
			s.toggleLyrics()
		}
		if ui.Button(c, "资料").Label("歌曲资料").Clicked() {
			if s.hasPlaying {
				s.openSongInfo(s.nowPlaying)
			} else {
				s.notice = "先在搜索或歌单里播放一首歌，再看歌曲资料"
			}
		}

		volW := float32(72)
		if narrow {
			volW = 60
		} else {
			ui.Text(c, "音量").TextColor(t.TextMuted).FontSize(CaptionSize)
		}
		vol := ui.Slider(c, &s.volume, 0, 1).Width(volW)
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
					if ui.Button(c, "关闭").Clicked() {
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
