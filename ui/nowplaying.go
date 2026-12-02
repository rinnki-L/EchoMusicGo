package ui

// Now Playing 全屏层（Cloudy ui_nowplaying.go / ui_backdrop_scenes.go）：
// 封面主色渐层背景（九种可选）+ 大封面 + 逐字高亮歌词 + 播放控件。
// 只用现有 player/lyrics/covers 能力，不引入新后端。
//
// 简化之处：Cloudy 的背景是 ShaderEffect + 离屏位图动画（九种动态场景），
// 这里按同一组九种语义用 MyGo 的 LinearGradient 静态渐层近似；不改字体
// 与素材，不搬它的液体/轨道动效。

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// npBackdropNames 是九种背景的名字（Cloudy backdrop_scenes 的九种场景语义）。
var npBackdropNames = []string{
	"氛围", "暮色", "极光", "深海", "暖阳", "雾霭", "霓虹", "夜色", "本色",
}

// npBackdrop 返回第 i 种背景的三段渐层，颜色由封面主色 base 派生。
func npBackdrop(base ui.Color, i int) ui.LinearGradient {
	dark := ui.Hex("#0b0b0d")
	stop := func(top, mid ui.Color) ui.LinearGradient {
		return ui.LinearGradient{Angle: 160, Stops: []ui.GradientStop{
			{Color: top, At: 0}, {Color: mid, At: 0.55}, {Color: dark, At: 1},
		}}
	}
	switch i {
	case 1: // 暮色：暖红压暗
		return stop(base.Mix(ui.Hex("#3b1d24"), 0.45), base.Mix(dark, 0.68))
	case 2: // 极光：青绿
		return stop(base.Mix(ui.Hex("#0d3b3a"), 0.5), base.Mix(ui.Hex("#123"), 0.6))
	case 3: // 深海：蓝
		return stop(base.Mix(ui.Hex("#102a4c"), 0.5), base.Mix(dark, 0.72))
	case 4: // 暖阳：橙
		return stop(base.Mix(ui.Hex("#5a3010"), 0.45), base.Mix(dark, 0.66))
	case 5: // 雾霭：灰
		return stop(base.Mix(ui.Hex("#3a3a40"), 0.55), base.Mix(dark, 0.78))
	case 6: // 霓虹：紫
		return stop(base.Mix(ui.Hex("#3b1746"), 0.5), base.Mix(dark, 0.7))
	case 7: // 夜色：近黑
		return stop(base.Mix(dark, 0.82), dark)
	case 8: // 本色：封面原色主导
		return stop(base.Mix(ui.Hex("#ffffff"), 0.12), base.Mix(dark, 0.45))
	default: // 氛围：默认缓渐层
		return stop(base.Mix(dark, 0.42), base.Mix(dark, 0.72))
	}
}

// npAccent 是当前曲目的主色；没有封面时退回中性灰。
func (s *Shell) npAccent() ui.Color {
	base := ui.Hex("#2c2c30")
	if s.hasPlaying && s.covers != nil {
		if c, ok := s.covers.accent(s.nowPlaying.CoverURL); ok {
			return c
		}
	}
	return base
}

func (s *Shell) toggleNowPlaying() {
	s.npOpen = !s.npOpen
	s.refresh()
}

func (s *Shell) closeNowPlaying() {
	if s.npOpen {
		s.npOpen = false
		s.refresh()
	}
}

// npLyrics 画当前行的逐字高亮（sung 用强调色、unsung 半透明白）。
func (s *Shell) npLyrics(c *ui.Context, pos time.Duration, accent ui.Color) {
	white := ui.Hex("#ffffff")
	sung, unsung, hasWords, ok := s.CurrentLyricHighlight(pos)
	if !ok {
		ui.Text(c, "暂无歌词").FontSize(BodySize).TextColor(white.Alpha(0.45))
		return
	}
	if !hasWords {
		// 纯 LRC 退化为整行高亮（Cloudy 的 stage/lyrics 同一取舍）。
		line := sung + unsung
		if line == "" {
			ui.Text(c, "♪").FontSize(30).FontWeight(700).TextColor(white.Alpha(0.5))
			return
		}
		ui.Text(c, line).FontSize(30).FontWeight(700).LetterSpacing(-0.6).
			TextColor(white).LineHeight(1.35).Wrap().MaxLines(3)
		return
	}
	ui.RichText(c,
		ui.Span{Text: sung, Color: accent, Weight: 700},
		ui.Span{Text: unsung, Color: white.Alpha(0.48), Weight: 700},
	).FontSize(30).LetterSpacing(-0.6).LineHeight(1.35).Wrap().MaxLines(3)
}

func (s *Shell) nowPlayingView(c *ui.Context) {
	if !s.npOpen {
		return
	}
	w, h := c.Size()
	white := ui.Hex("#ffffff")
	accent := s.npAccent()
	if s.npBackground < 0 || s.npBackground >= len(npBackdropNames) {
		s.npBackground = 0
	}
	pos := time.Duration(0)
	if s.player != nil {
		pos = s.player.Position()
	}

	ui.Overlay(c, func() {
		root := ui.Box(c.Key("now-playing")).Absolute().
			Left(0).Top(0).Width(w).Height(h).Background(ui.Hex("#0b0b0d"))
		root.LinearGradient(npBackdrop(accent, s.npBackground))
		root.TextColor(white)
		root.Children(func() {
			// 顶栏：关闭 + 标题 + 九种背景切换。
			ui.Row(c).FillWidth().Padding(18, 24).Gap(10).AlignItems(ui.Center).Children(func() {
				if iconButtonColor(c, iconChevronDown, "收起播放页", "收起播放页", white).Clicked() {
					s.closeNowPlaying()
				}
				ui.Column(c).Grow(1).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "正在播放").FontSize(12.5).FontWeight(600).TextColor(white.Alpha(0.7))
					if s.hasPlaying {
						ui.Text(c, songTitle(s.nowPlaying)).FontSize(13).TextColor(white).MaxLines(1)
					}
				})
				bg := npBackdropNames[s.npBackground]
				if pillButton(c, nil, bg, white.Alpha(0.14), white).Clicked() {
					s.npBackground = (s.npBackground + 1) % len(npBackdropNames)
				}
			})

			// 主体：左封面、右歌词（窄窗时列排）。
			body := ui.Row(c).Fill().Grow(1).Padding(0, 40, 12, 40).Gap(32).AlignItems(ui.Center)
			if w < 780 {
				body = ui.Column(c).Fill().Grow(1).Padding(0, 24, 12, 24).Gap(20).AlignItems(ui.Center)
			}
			body.Children(func() {
				side := float32(260)
				if w < 780 {
					side = 180
				}
				cover := ui.Box(c).Size(side, side).Radius(PaneRadius).Center().
					Shadow(0, 24, 56, -16, ui.RGBA(0, 0, 0, 0.6))
				if s.hasPlaying {
					cover.Children(func() {
						s.coverElem(c, s.nowPlaying.CoverURL, side, side, CoverCard)
					})
				} else {
					cover.Background(white.Alpha(0.08))
					cover.Children(func() { ui.Icon(c, iconNote).Size(side*0.3, side*0.3).TextColor(white.Alpha(0.35)) })
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(16).Children(func() {
					if s.hasPlaying {
						ui.Text(c, songTitle(s.nowPlaying)).FontSize(cloudySectionLargeSize).
							FontWeight(700).LetterSpacing(-0.4).TextColor(white).MaxLines(1)
						ui.Text(c, artistsOf(s.nowPlaying)).FontSize(BodySize).
							TextColor(white.Alpha(0.7)).MaxLines(1)
					}
					ui.Box(c).FillWidth().Grow(1).Clip().Children(func() {
						ui.Scroll(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().Children(func() {
							ui.Column(c).FillWidth().Gap(12).Children(func() {
								s.npLyrics(c, pos, accent)
							})
						})
					})
				})
			})

			// 底部控件：播放模式 / 上一首 / 播放暂停 / 下一首 / 歌词 / 队列。
			ui.Row(c).FillWidth().Padding(12, 40, 24, 40).Gap(18).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				if iconButtonColor(c, iconModeLoop, s.currentPlayMode(), "切换播放模式", white).Clicked() {
					s.cyclePlayMode()
				}
				if iconButtonColor(c, iconPrev, "上一首", "上一首", white).Clicked() {
					s.prevSong()
				}
				playing := s.player != nil && s.player.Playing()
				if accentPlayButton(c, playing, 56).Clicked() {
					s.togglePlay()
				}
				if iconButtonColor(c, iconNext, "下一首", "下一首", white).Clicked() {
					s.nextSong()
				}
				if iconButtonColor(c, iconLyrics, "歌词面板", "歌词面板", white).Clicked() {
					s.toggleLyrics()
				}
				if iconButtonColor(c, iconQueue, "播放队列", "播放队列", white).Clicked() {
					s.queueOpen = !s.queueOpen
					s.refresh()
				}
				ui.Text(c, fmt.Sprintf("%s / %s", formatClock(pos), formatClock(s.playerDuration()))).
					FontSize(11.5).TextColor(white.Alpha(0.6))
			})
		})
	})
}

// playerDuration 只读当前时长；nil player 返回 0。
func (s *Shell) playerDuration() time.Duration {
	if s.player == nil {
		return 0
	}
	return s.player.Duration()
}
