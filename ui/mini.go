package ui

// 迷你播放器视图（独立紧凑窗口，380×156）。
//
// 无边框窗口没有标题栏，所以整块区域都是拖动柄（DragWindow），只有按钮
// 是可交互元素——MyGo 的拖窗判定要求指针下的第一个交互元素「只负责拖动」
// （ui/input.go:642），因此标题/封面不能再挂 OnClick，否则点到那里就拖不动。
// 回主界面用「主界面」按钮，关闭用「×」。
//
// 布局按固定高度分配，避免内容溢出窗口：标题行 24、主体 56、进度 18。
// 只读进度条每帧从 player.Position/Duration 取值；播放中每 100ms 请求
// 下一帧。所有元素都在 UI 线程构建，不在 goroutine 里碰。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// MiniView 返回迷你播放器窗口的视图。
func MiniView(s *Shell) func(c *ui.Context) { return s.miniView }

func (s *Shell) showMain() {
	if s.deps.ShowMain != nil {
		s.deps.ShowMain()
	}
}

// toggleMini 隐藏/显示迷你窗口（迷你视图里的关闭按钮用）。
func (s *Shell) toggleMini() {
	if s.deps.ToggleMini != nil {
		s.deps.ToggleMini()
	}
}

// toggleDesktopLyrics 隐藏/显示桌面歌词（歌词窗口里的关闭按钮用）。
func (s *Shell) toggleDesktopLyrics() {
	if s.deps.ToggleDesktopLyrics != nil {
		s.deps.ToggleDesktopLyrics()
	}
}

func (s *Shell) miniView(c *ui.Context) {
	s.pal = s.applyTheme(c)
	t := c.Theme()
	s.syncQueueCurrent()

	var pos, dur time.Duration
	if s.player != nil {
		pos = s.player.Position()
		dur = s.player.Duration()
	}

	title := "未在播放"
	artist := "在主界面选一首歌"
	artistColor := t.TextMuted
	if s.hasPlaying {
		title = songTitle(s.nowPlaying)
		artist = artistsOf(s.nowPlaying)
	}
	if s.playErr != "" {
		artist = s.playErr
		artistColor = t.Danger
	}

	// 整块可拖动；子元素里只有按钮是交互元素。
	ui.Column(c).Fill().Padding(10, 12).Gap(6).Background(t.Background).
		DragWindow().Children(func() {
		// 标题行：曲名 + 主界面 + 关闭。曲名不挂点击，保证这一条能拖窗。
		ui.Row(c).FillWidth().Height(24).Gap(6).DragWindow().Children(func() {
			ui.Text(c, title).Bold().MaxLines(1).Grow(1).FontSize(BodySize)
			if pillButton(c, nil, "主界面", t.SurfaceHover, t.Text).Clicked() {
				s.showMain()
			}
			if iconButton(c, iconClose, "关闭迷你窗", "关闭迷你窗").Clicked() {
				s.toggleMini()
			}
		})

		// 主体行：封面 + 歌手 + 三个控制按钮。
		ui.Row(c).FillWidth().Height(56).Gap(10).DragWindow().Children(func() {
			s.coverElem(c, s.nowPlaying.CoverURL, 56, 56, CoverMedia)

			ui.Column(c).Grow(1).Justify(ui.Center).DragWindow().Children(func() {
				ui.Text(c, artist).TextColor(artistColor).FontSize(CaptionSize).MaxLines(1)
			})

			ui.Row(c).Gap(4).Children(func() {
				if iconButton(c, iconPrev, "上一首", "上一首").Clicked() {
					s.prevSong()
				}
				if accentPlayButton(c, s.player != nil && s.player.Playing(), 32).Clicked() {
					s.togglePlay()
				}
				if iconButton(c, iconNext, "下一首", "下一首").Clicked() {
					s.nextSong()
				}
				if pillButton(c, nil, playModeLabel(s.currentPlayMode()), t.SurfaceHover, t.Text).Clicked() {
					s.cyclePlayMode()
				}
			})
		})

		// 进度行：可拖动 seek 的滑杆 + 时间（拖动即定位）。
		seconds := dur.Seconds()
		if seconds <= 0 {
			seconds = 0.001
		}
		s.miniSeek = pos.Seconds()
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if sl := ui.Slider(c, &s.miniSeek, 0, seconds).Grow(1).Label("播放进度"); sl.Changed() {
				if s.player != nil {
					s.player.Seek(time.Duration(s.miniSeek * float64(time.Second)))
				}
			}
			ui.Text(c, formatDuration(pos)+" / "+formatDuration(dur)).
				TextColor(t.TextMuted).FontSize(CaptionSize)
		})

		// 音量行：拖动立即生效，松手保存（与设置页/播放栏同一链路）。
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconVolume).Size(14, 14).TextColor(t.TextMuted)
			vol := ui.Slider(c, &s.volume, 0, 1).Grow(1).Label("音量")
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
			ui.Text(c, percentText(s.volume)).Width(40).
				TextColor(t.TextMuted).FontSize(CaptionSize)
		})
	})

	if s.player != nil && s.player.Playing() {
		c.After(100 * time.Millisecond)
		c.Invalidate()
	}
}
