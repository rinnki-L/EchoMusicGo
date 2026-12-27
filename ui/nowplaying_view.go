package ui

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/player"
)

// nowPlayingView 构建全屏层。
func (s *Shell) nowPlayingView(c *ui.Context) {
	if !s.npOpen && !s.npClosing {
		return
	}
	w, h := c.Size()
	white := ui.Hex("#ffffff")
	accent := s.npAccent()
	if !s.npSceneLoad {
		s.npSceneLoad = true
		if s.deps.LoadNpScene != nil {
			if sc, st, sp, err := s.deps.LoadNpScene(); err == nil {
				s.npBackground, s.npStageStyle, s.npSparks = sc, st, sp
			}
		}
	}
	if s.npBackground < 0 || s.npBackground > len(npSceneLabels) {
		s.npBackground = 0
	}
	if s.npStageStyle < 0 || s.npStageStyle >= len(npStageStyles) {
		s.npStageStyle = 0
	}
	pos := time.Duration(0)
	if s.player != nil {
		pos = s.player.Position()
	}
	// 分析只在本页开启。
	player.SetAnalyzing(s.npTab == npTabAnalysis && !s.npClosing)
	if s.npTab != npTabAnalysis {
		s.an.paused = 0
	}
	s.npStepBackdrop(c, accent)
	s.npEnsureCounts()

	if s.npClosing && !motionEnabled {
		s.npOpen, s.npClosing = false, false
		player.SetAnalyzing(false)
		s.closeNpVideos()
		return
	}
	open := s.npOpen && !s.npClosing
	k := s.npMorphProgress(c, open)

	ui.Overlay(c, func() {
		// 播放页展开时把主界面压暗到 0.4，收回时还原。
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.4*(1-k)))

		x, y, ww, hh, radius := npMorphGeometry(w, h, k)
		root := ui.Box(c.Key("now-playing")).Absolute().Left(x).Top(y).Width(ww).Height(hh).
			Radius(radius).Clip().Background(ui.Hex("#0b0b0d")).TextColor(white)
		root.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Clip(r, max(radius, 0), func() {
				if s.npBackground < len(npSceneLabels) && p.Accelerated() {
					cw, ch := int(r.W/2)+1, int(r.H/2)+1
					if s.npBgCanvas == nil || s.npBgScene != s.npBackground || s.npBgAccent != accent {
						s.npBgCanvas = ui.NewCanvas(cw, ch)
						s.npBgScene = s.npBackground
						s.npBgAccent = accent
						s.npBgAt = time.Time{}
					} else if bw, bh := s.npBgCanvas.Size(); bw != cw || bh != ch {
						s.npBgCanvas = ui.NewCanvas(cw, ch)
						s.npBgAt = time.Time{}
					}
					now := p.Now()
					playing := s.npPlaying()
					due := s.npBgAt.IsZero() || now.Sub(s.npBgAt) >= 33*time.Millisecond
					if due && (playing || s.npBgAt.IsZero()) {
						s.npBgAt = now
						drift, bass := float32(s.npDrift), s.npBass
						scene := s.npBackground
						s.npBgCanvas.Draw(p, func(cp *ui.Painter) {
							drawBackdropScene(cp, ui.Rect{W: float32(cw), H: float32(ch)}, scene, accent, drift, bass, 1)
						})
					}
					p.ImageRegion(s.npBgCanvas.Bitmap(), ui.Rect{}, r, ui.ImageOptions{})
					if playing {
						p.After(33 * time.Millisecond)
					}
				} else {
					// 封面色静态背景，或无 GPU（含测试）：便宜的两段渐层。
					top, foot := npFallbackGradient(accent)
					p.FillGradient(r, ui.LinearGradient{Angle: 160, Stops: []ui.GradientStop{
						{Color: top, At: 0}, {Color: foot, At: 1},
					}}, 0)
				}
				// 底部压暗，保证控件可读。
				p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.RGBA(0, 0, 0, 0), At: 0.6}, {Color: ui.RGBA(0, 0, 0, 0.35), At: 1},
				}}, 0)
			})
		})
		if s.npClosing && k <= 0.001 {
			s.npOpen, s.npClosing = false, false
			player.SetAnalyzing(false)
			s.closeNpVideos()
			return
		}
		hovering := root.Hovered()
		if hovering {
			s.npLastMove = c.Now()
			s.npCalm = false
		} else if !s.npLastMove.IsZero() && c.Now().Sub(s.npLastMove) > 2500*time.Millisecond {
			s.npCalm = true
		}
		// 顶栏/页签先出现；主体内容最后淡入，让飞行中的封面/标题/进度/
		// 播放键落到位置后不出现重影。
		chromeK := clamp01((k - 0.45) / 0.25)
		bodyK := clamp01((k - 0.82) / 0.18)
		ui.Box(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().Opacity(chromeK).
			Children(func() {
				s.npTopBar(c, white)
				if !s.npCalm {
					s.npTabsBar(c, ww, white)
				}
				if s.npComments {
					// 评论抽屉占右侧，主体让出宽度。
					s.npCommentDrawer(c, ww, hh, white)
				}
			})
		bodyW := ww
		if s.npComments {
			bodyW = ww - npDrawerW(ww)
		}
		// 结构本身始终构建（透明/裁剪），测试与无障碍读得到页签与列表。
		ui.Box(c).Absolute().Left(0).Top(96).Width(bodyW).Height(max(0, hh-96)).
			Opacity(bodyK).Children(func() {
			s.npBody(c, pos, accent, bodyW, max(hh, 96), white)
		})
		// 弹幕层覆盖在主体之上；默认关闭时完全不建元素。
		if s.barrageEnabled && s.hasPlaying {
			ui.Box(c).Absolute().Left(0).Top(96).Width(bodyW).Height(max(0, hh-96)).
				Children(func() {
					s.barrageLayer(c, barrageModeSong, s.nowPlaying.Hash)
				})
		}
		s.npBarragePanel(c, ww, hh, white)
		s.npFlyLayer(c, x, y, ww, hh, w, h, k, pos, accent, white)
	})
}

// npFlyLayer 画展开/收回时的飞行封面、标题、进度与播放键：各自从播放栏
// 位置插值到歌词页左列的最终位置，最后 20% 淡出交给真实内容。
func (s *Shell) npFlyLayer(c *ui.Context, x, y, ww, hh, w, h, k float32,
	pos time.Duration, accent, white ui.Color) {
	if k <= 0.001 || k >= 0.999 {
		return
	}
	flyK := 1 - clamp01((k-0.80)/0.18)
	if flyK <= 0.01 {
		return
	}
	g := npFlyGeometry(w, h)
	song := s.nowPlaying
	ly := ui.Box(c).Absolute().Left(x).Top(y).Width(ww).Height(hh).Clip().PassThrough()
	ly.Children(func() {
		cover := npLerpRect(g.coverS, g.coverE, k)
		ui.Box(c.Key("np-fly-cover")).Absolute().Left(cover.X - x).Top(cover.Y - y).
			Width(cover.W).Height(cover.H).Label("封面飞行").Opacity(flyK).
			Children(func() {
				s.coverElem(c, song.CoverURL, cover.W, cover.H, CoverCard)
			})

		title := npLerpRect(g.titleS, g.titleE, k)
		font := 13.5 + (22-13.5)*k
		ui.Text(c, songTitle(song)).Absolute().Left(title.X - x).Top(title.Y - y).
			Width(title.W).FontSize(font).FontWeight(700).TextColor(white).
			SingleLine().Opacity(flyK)

		scrub := npLerpRect(g.scrubS, g.scrubE, k)
		dur := s.playerDuration()
		frac := float32(0)
		if dur > 0 {
			frac = clamp01(float32(pos) / float32(dur))
		}
		ui.Box(c).Absolute().Left(scrub.X - x).Top(scrub.Y - y).
			Width(scrub.W).Height(max(3, scrub.H)).Opacity(flyK).
			Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, white.Alpha(0.20), r.H/2)
				if frac > 0 {
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, accent, r.H/2)
				}
			})

		play := npLerpRect(g.playS, g.playE, k)
		accentPlayButton(c, s.npPlaying(), play.W, s.lang()).
			Absolute().Left(play.X - x).Top(play.Y - y).Opacity(flyK)
	})
}

// npDrawerW 是评论抽屉宽度。
func npDrawerW(w float32) float32 { return min(380, w*0.34) }

// npTopBar 是顶栏：收起 + 右上角窗口三大控件。
func (s *Shell) npTopBar(c *ui.Context, white ui.Color) {
	ui.Row(c).Absolute().Left(0).Top(0).FillWidth().Height(52).Padding(10, 20).
		AlignItems(ui.Center).Gap(10).Children(func() {
		if iconButtonColor(c, iconChevronDown, "收起播放页", "收起播放页", white).Clicked() {
			s.closeNowPlaying()
		}
		ui.Spacer(c).Grow(1)
		s.windowControls(c, white)
	})
}

// npSceneMenu 打开八景 + 封面色静态背景的菜单。
func (s *Shell) npSceneMenu(c *ui.Context, x, y float32) {
	labels := npSceneAllLabels()
	items := make([]cloudyMenuItem, 0, len(labels))
	for i, name := range labels {
		label := name
		if i == s.npBackground {
			label = "· " + name
		}
		i := i
		items = append(items, cloudyMenuItem{Label: label, Icon: iconNote, Do: func() {
			s.npBackground = i
			s.saveNpScene()
			s.refresh()
		}})
	}
	s.openCloudyMenu(x, y, items)
}

// npSceneAllLabelSet 是八景 + 封面静态背景的名称，包级只读切片，只构造一次。
var npSceneAllLabelSet = append(append([]string{}, npSceneLabels...), "封面")

// npSceneAllLabels 返回八景 + 封面静态背景的名称（共享只读切片，调用方不得修改）。
func npSceneAllLabels() []string {
	return npSceneAllLabelSet
}

// saveNpScene 落盘背景/律动设置（未接入则忽略）。
func (s *Shell) saveNpScene() {
	if s.deps.SaveNpScene != nil {
		_ = s.deps.SaveNpScene(s.npBackground, s.npStageStyle, s.npSparks)
	}
}

// npTabsBar 画页签：滑动胶囊（按选中页签），律动页右侧出现「律动效果」菜单。
func (s *Shell) npTabsBar(c *ui.Context, w float32, white ui.Color) {
	const tabH, gap = float32(30), float32(6)
	widths := make([]float32, len(npTabs))
	total := float32(0)
	for i, label := range npTabs {
		tw, _ := c.MeasureText(0, ui.Span{Text: label, Size: 13, Weight: 600})
		widths[i] = tw + 28
		total += widths[i]
	}
	total += gap * float32(len(npTabs)-1)
	x := (w - total) / 2
	// 胶囊：选中页签位置，滑动到目标。
	px := x
	for i := 0; i < s.npTab && i < len(widths); i++ {
		px += widths[i] + gap
	}
	targetW := widths[s.npTab]
	if s.npPillW == 0 {
		s.npPillX, s.npPillW = px, targetW
	} else if s.npPillX != px || s.npPillW != targetW {
		s.npPillX += (px - s.npPillX) * 0.35
		s.npPillW += (targetW - s.npPillW) * 0.35
		if npAbs32(px-s.npPillX) < 0.5 && npAbs32(targetW-s.npPillW) < 0.5 {
			s.npPillX, s.npPillW = px, targetW
		} else {
			c.After(16 * time.Millisecond)
		}
	}
	ui.Box(c).Absolute().Left(s.npPillX).Top(58).Width(s.npPillW).Height(tabH).
		Radius(999).Background(white.Alpha(0.16))
	ui.Row(c).Absolute().Left(x).Top(58).Height(tabH).Gap(gap).AlignItems(ui.Center).Children(func() {
		for i, label := range npTabs {
			i := i
			b := ui.ButtonBase(c).Width(widths[i]).Height(tabH).Radius(999).
				AlignItems(ui.Center).Label(label)
			col := white.Alpha(0.55)
			if i == s.npTab {
				col = white
			} else if b.Hovered() {
				b = b.Background(white.Alpha(0.06))
			}
			b.Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(col)
			})
			if b.Clicked() {
				s.setNpTab(i)
			}
		}
	})
	// 页签行左侧的页面专属控件：选歌的队列搜索、律动页的「律动效果」。
	switch s.npTab {
	case npTabWall:
		ui.Box(c).Absolute().Left(20).Top(58).Width(min(float32(220), w*0.22)).Height(tabH).
			Children(func() { s.npWallFindField(c, white) })
	case npTabStage:
		ui.Box(c).Absolute().Left(20).Top(58).Children(func() {
			label := npStageStyles[s.npStageStyle]
			if s.npSparks {
				label += " · 火花"
			}
			b := pillButton(c, nil, "律动效果："+label, white.Alpha(0.14), white)
			if b.Clicked() {
				bd := b.Bounds()
				s.npRhythmMenu(c, bd.X, bd.Y+bd.H+4)
			}
		})
	}
	// 背景与评论下移到页签行右端，与五个页签横向对齐。
	ui.Row(c).Absolute().Right(20).Top(58).Height(tabH).Gap(8).AlignItems(ui.Center).Children(func() {
		scene := "背景 · " + npSceneAllLabels()[s.npBackground]
		sb := pillButton(c, iconNote, scene, white.Alpha(0.14), white)
		if sb.Clicked() {
			bd := sb.Bounds()
			s.npSceneMenu(c, bd.X, bd.Y+bd.H+4)
		}
		bLabel := "弹幕"
		if s.barrageEnabled {
			bLabel = "弹幕 · 开"
		}
		if pillButton(c, nil, bLabel, white.Alpha(0.14), white).Clicked() {
			s.toggleBarragePanel(barrageModeSong)
		}
		cmt := "评论"
		if s.npCommentCnt > 0 {
			cmt = "评论 " + strconv.FormatUint(s.npCommentCnt, 10)
		}
		if pillButton(c, nil, cmt, white.Alpha(0.14), white).Clicked() {
			s.openNpComments()
		}
	})
}

// npRhythmMenu 打开律动效果菜单：三风格 + 火花开关。
func (s *Shell) npRhythmMenu(c *ui.Context, x, y float32) {
	items := make([]cloudyMenuItem, 0, len(npStageStyles)+1)
	for i, name := range npStageStyles {
		label := name
		if i == s.npStageStyle {
			label = "· " + name
		}
		i := i
		items = append(items, cloudyMenuItem{Label: label, Icon: iconNote, Do: func() {
			s.npStageStyle = i
			s.saveNpScene()
			s.refresh()
		}})
	}
	spark := "开启火花"
	if s.npSparks {
		spark = "关闭火花"
	}
	items = append(items, cloudyMenuItem{Label: spark, Icon: iconNote, Do: func() {
		s.npSparks = !s.npSparks
		s.saveNpScene()
		s.refresh()
	}})
	s.openCloudyMenu(x, y, items)
}

// npBody 按页签画主体。
func (s *Shell) npBody(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	switch s.npTab {
	case npTabStage:
		s.npStage(c, pos, accent, w, h, white)
	case npTabAnalysis:
		s.npAnalysisPane(c, pos, accent, w, h, white)
	case npTabQueue:
		s.npQueuePane(c, accent, white)
	case npTabWall:
		s.npWallPane(c, pos, accent, w, h, white)
	default:
		s.npLyricsPane(c, pos, accent, w, h, white)
	}
}
