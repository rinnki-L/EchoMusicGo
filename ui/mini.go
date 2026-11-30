package ui

// 迷你播放器视图（独立紧凑窗口，约 380×140）。
//
// 只读进度条：每帧从 player.Position/Duration 取值；播放中每 100ms 请求
// 下一帧，保证进度走动。所有元素都在 UI 线程构建，不在 goroutine 里碰。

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

func (s *Shell) miniView(c *ui.Context) {
	t := c.Theme()
	s.syncQueueCurrent()

	var pos, dur time.Duration
	if s.player != nil {
		pos = s.player.Position()
		dur = s.player.Duration()
	}
	ratio := 0.0
	if dur > 0 {
		ratio = clampF(float64(pos)/float64(dur), 0, 1)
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

	ui.Column(c).Fill().Padding(12).Gap(6).Background(t.Surface).Children(func() {
		ui.Row(c).Grow(1).Gap(10).Children(func() {
			s.coverElem(c, s.nowPlaying.CoverURL, 64, 64).
				OnClick(func() { s.showMain() })

			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, title).Bold().MaxLines(1).
					OnClick(func() { s.showMain() })
				ui.Text(c, artist).TextColor(artistColor).FontSize(11).MaxLines(1)

				ui.Row(c).Gap(6).Children(func() {
					if ui.Button(c, "⏮").Clicked() {
						s.prevSong()
					}
					playLabel := "播放"
					if s.player != nil && s.player.Playing() {
						playLabel = "暂停"
					}
					if ui.PrimaryButton(c, playLabel).Clicked() {
						s.togglePlay()
					}
					if ui.Button(c, "⏭").Clicked() {
						s.nextSong()
					}
				})
			})
		})

		ui.Progress(c, ratio).FillWidth().Height(4).Label("播放进度")
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, formatDuration(pos)+" / "+formatDuration(dur)).
				TextColor(t.TextMuted).FontSize(10)
		})
	})

	if s.player != nil && s.player.Playing() {
		c.After(100 * time.Millisecond)
		c.Invalidate()
	}
}
