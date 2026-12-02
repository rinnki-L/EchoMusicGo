package ui

// Now Playing 全屏层（Cloudy ui_nowplaying.go / ui_stage.go 的移植）：
// 顶部页签（歌词/律动/待播清单）+ 居中巨幕歌词（分段高亮 + 发光）+
// 背景场景菜单 + 律动效果 + 底部播放控件。
//
// 与首轮静态渐层版的区别：舞台页不再左侧小封面+右侧小歌词，而是 Cloudy
// 那种满屏歌词；背景八景取 Cloudy 的真实名字，星空/月夜叠加星点。
// ShaderEffect 场景（烟雾/丝绸/极光等）仍用渐层近似，见文件末尾说明。

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Cloudy backdrop_scenes.go:485-512 的八种场景名。
var npBackdropNames = []string{
	"烟雾", "丝绸", "光斑", "极光", "星空", "深海", "波纹", "月夜",
}

// npBackdrop 返回第 i 景的三段渐层，颜色由封面主色 base 派生。
func npBackdrop(base ui.Color, i int) ui.LinearGradient {
	dark := ui.Hex("#0b0b0d")
	stop := func(top, mid ui.Color) ui.LinearGradient {
		return ui.LinearGradient{Angle: 160, Stops: []ui.GradientStop{
			{Color: top, At: 0}, {Color: mid, At: 0.55}, {Color: dark, At: 1},
		}}
	}
	switch i {
	case 1: // 丝绸
		return stop(base.Mix(ui.Hex("#4a2f3a"), 0.45), base.Mix(dark, 0.68))
	case 2: // 光斑
		return stop(base.Mix(ui.Hex("#223a5c"), 0.5), base.Mix(dark, 0.72))
	case 3: // 极光
		return stop(base.Mix(ui.Hex("#0d3b3a"), 0.5), base.Mix(ui.Hex("#101a2e"), 0.55))
	case 4: // 星空
		return stop(base.Mix(ui.Hex("#141a3d"), 0.55), base.Mix(dark, 0.78))
	case 5: // 深海
		return stop(base.Mix(ui.Hex("#102a4c"), 0.5), base.Mix(dark, 0.72))
	case 6: // 波纹
		return stop(base.Mix(ui.Hex("#15384a"), 0.5), base.Mix(dark, 0.7))
	case 7: // 月夜
		return stop(base.Mix(ui.Hex("#1b2440"), 0.55), base.Mix(dark, 0.8))
	default: // 烟雾
		return stop(base.Mix(dark, 0.42), base.Mix(dark, 0.72))
	}
}

// npAccent 是当前曲目的主色；没有封面时退回中性深色。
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

// npTabs 是 Cloudy 的播放页页签（评论是右侧抽屉，不是页签）。
var npTabs = []string{"歌词", "律动", "待播清单"}

// npStageLyrics 是 Cloudy ui_stage.go:98 的巨幕歌词：字号
// min(64,max(36,w*0.045)) / 800，居中，分段高亮 + accent 发光。
func (s *Shell) npStageLyrics(c *ui.Context, pos time.Duration, accent ui.Color, w float32) {
	white := ui.Hex("#ffffff")
	f := min(float32(64), max(float32(36), w*0.045))
	sung, unsung, hasWords, ok := s.CurrentLyricHighlight(pos)
	if !ok {
		ui.Text(c, "暂无歌词").FontSize(BodySize).TextColor(white.Alpha(0.45))
		return
	}
	line := sung + unsung
	if line == "" {
		ui.Text(c, "♪").FontSize(f).FontWeight(700).TextColor(white.Alpha(0.5))
		return
	}
	var spans []ui.Span
	if hasWords {
		spans = []ui.Span{
			{Text: sung, Color: accent.Mix(white, 0.35), Weight: 800},
			{Text: unsung, Color: white, Weight: 800},
		}
	} else {
		spans = []ui.Span{{Text: line, Color: white, Weight: 800}}
	}
	ui.RichText(c, spans...).FontSize(f).FontWeight(800).LetterSpacing(-0.6).
		LineHeight(1.2).Wrap().MaxLines(3).TextShadow(0, 0, f*0.22, accent.Alpha(0.85))
	// 下一句：Cloudy stage 的译文位（ui_stage.go:159-168）。
	_, next, ok := s.CurrentLyricLine(pos)
	if ok && next != "" {
		ui.Text(c, next).FontSize(18).FontWeight(600).
			TextColor(white.Alpha(0.72)).MaxLines(1)
	}
}

// npLyrics 保留旧签名给既有测试/调用；内部转给舞台版巨幕歌词。
func (s *Shell) npLyrics(c *ui.Context, pos time.Duration, accent ui.Color) {
	w, _ := c.Size()
	s.npStageLyrics(c, pos, accent, w)
}

// npStars 给星空/月夜叠一层确定性的星点（Cloudy 是 shader 粒子，这里用
// Painter 按 seed 画点；30fps 的缓慢闪烁）。
func npStars(c *ui.Context, density float32) {
	ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.AnimationFrameRate(30)
			now := float32(p.Now().UnixNano()) / 1e9
			n := int(density * 90)
			for i := 0; i < n; i++ {
				x := math.Mod(float64(i*73856093), float64(r.W))
				y := math.Mod(float64(i*19349663), float64(r.H*0.72))
				a := float32(0.25 + 0.35*(1+math.Sin(float64(now)*1.7+float64(i)))/2)
				p.Fill(ui.Rect{X: r.X + float32(x), Y: r.Y + float32(y), W: 2, H: 2},
					ui.Hex("#ffffff").Alpha(a), 1)
			}
		})
}

// npBackdropMenu 用统一的 Cloudy 菜单列出八景（Cloudy 实际在设置里选，
// 这里为方便在播放页直接切换）。
func (s *Shell) npBackdropMenu(c *ui.Context, x, y float32) {
	items := make([]cloudyMenuItem, 0, len(npBackdropNames))
	for i, name := range npBackdropNames {
		selected := i == s.npBackground
		label := name
		if selected {
			label = "· " + name
		}
		i := i
		items = append(items, cloudyMenuItem{
			Label: label, Icon: iconNote,
			Do: func() { s.npBackground = i; s.refresh() },
		})
	}
	s.openCloudyMenu(x, y, items)
}

// npRhythms 是 Cloudy 的四种律动效果（ui_stage_styles.go:21-25）。
var npRhythms = []string{"流光", "云阶", "倾诉", "火花"}

// npRhythmMenu 打开律动效果菜单，末项是关闭。
func (s *Shell) npRhythmMenu(c *ui.Context, x, y float32) {
	items := make([]cloudyMenuItem, 0, len(npRhythms)+1)
	for i, name := range npRhythms {
		label := name
		if i+1 == s.npRhythm {
			label = "· " + name
		}
		i := i
		items = append(items, cloudyMenuItem{Label: label, Icon: iconNote, Do: func() {
			s.npRhythm = i + 1
			s.refresh()
		}})
	}
	items = append(items, cloudyMenuItem{Label: "关闭律动", Icon: iconClose, Danger: true, Do: func() {
		s.npRhythm = 0
		s.refresh()
	}})
	s.openCloudyMenu(x, y, items)
}

// npSparks 是 Cloudy 火花的简化版（ui_stage_styles.go:63-95）：
// 9 条从歌词区向外发散的线段，按时间振荡；motionOff 时完全不画。
func npSparks(c *ui.Context, w, h float32) {
	ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.AnimationFrameRate(30)
			t := float64(p.Now().UnixNano()) / 1e9
			col := ui.Hex("#ffffff").Alpha(0.45)
			for i := 0; i < 9; i++ {
				a := float64(i)*0.698 + t*0.6
				reach := 60 + 90*math.Abs(math.Sin(t*1.3+float64(i)))
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				p.Line(cx+float32(math.Cos(a)*40), cy+float32(math.Sin(a)*20),
					cx+float32(math.Cos(a)*reach), cy+float32(math.Sin(a)*reach*0.6),
					1.5, col)
			}
		})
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
			if s.npBackground == 4 || s.npBackground == 7 {
				npStars(c, 1)
			}
			// 顶栏：收起 / 歌名 / 背景场景胶囊。
			ui.Row(c).FillWidth().Padding(14, 28).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "正在播放").FontSize(12.5).FontWeight(600).TextColor(white.Alpha(0.7))
					if s.hasPlaying {
						ui.Text(c, songTitle(s.nowPlaying)).FontSize(13).TextColor(white).MaxLines(1)
					}
				})
			})
			// 收起按钮（独立定位，保证命中）。
			ui.Box(c).Absolute().Left(18).Top(14).Children(func() {
				if iconButtonColor(c, iconChevronDown, "收起播放页", "收起播放页", white).Clicked() {
					s.closeNowPlaying()
				}
			})
			ui.Box(c).Absolute().Right(20).Top(14).Children(func() {
				scene := npBackdropNames[s.npBackground]
				b := pillButton(c, nil, scene, white.Alpha(0.14), white)
				if b.Clicked() {
					bounds := b.Bounds()
					s.npBackdropMenu(c, bounds.X, bounds.Y+bounds.H+4)
				}
			})

			// 页签行（Cloudy paneTabs：半透明胶囊，选中的白底白字）。
			ui.Row(c).Absolute().Left((w - 300) / 2).Top(58).Gap(6).Children(func() {
				for i, label := range npTabs {
					tab := i
					b := ui.ButtonBase(c).Height(28).Padding(0, 14).Radius(999).
						AlignItems(ui.Center).Label(label)
					if tab == s.npTab {
						b = b.Background(white.Alpha(0.14))
					} else if b.Hovered() {
						b = b.Background(white.Alpha(0.06))
					}
					col := white.Alpha(0.55)
					if tab == s.npTab {
						col = white
					}
					b.Children(func() {
						ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(col)
					})
					if b.Clicked() {
						s.npTab = tab
						s.refresh()
					}
				}
			})

			// 主体。
			ui.Box(c).Fill().Grow(1).Padding(0, 40, 8, 40).Children(func() {
				switch s.npTab {
				case 2: // 待播清单
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "待播清单").FontSize(SectionSize).FontWeight(700).TextColor(white)
						items := s.queue.Items()
						if len(items) == 0 {
							cloudyEmpty(c, "队列为空：先播放一首歌")
							return
						}
						rows := mapRows(items)
						s.trackRows(c, c.Theme(), &s.queueList, rows, true)
					})
				default: // 歌词 / 律动
					if s.npRhythm == 4 && motionEnabled {
						npSparks(c, w, h)
					}
					ui.Column(c).FillWidth().FillHeight().AlignItems(ui.Center).
						Justify(ui.Center).Gap(18).Children(func() {
						s.npStageLyrics(c, pos, accent, w)
						if s.npTab == 1 {
							label := "律动效果"
							if s.npRhythm > 0 {
								label = npRhythms[s.npRhythm-1]
							}
							rb := pillButton(c, nil, label, white.Alpha(0.14), white)
							if rb.Clicked() {
								b := rb.Bounds()
								s.npRhythmMenu(c, b.X, b.Y+b.H+4)
							}
						}
					})
				}
			})

			// 底部控件。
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
