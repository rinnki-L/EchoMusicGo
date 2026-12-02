package ui

// Now Playing 全屏层（Cloudy 1.4.2 ui_nowplaying.go / ui_stage.go / ui_analysis.go
// / ui_queue.go / ui_comment_drawer.go 的移植，AGPL-3.0）。
//
// 五个页签：歌词 / 律动 / 分析 / 待播清单 / 选歌；右侧评论抽屉可与歌词、分析
// 并存。背景是八景 shader（见 backdrop.go），从播放栏展开、收回。控件在指针
// 离开或静止后收拢（npCalm）。
//
// 依赖方向 ui → player：分析页直接读 player 的 PCM 旁路分析（player/analysis.go）。

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/player"
)

// 页签下标。
const (
	npTabLyrics = iota
	npTabStage
	npTabAnalysis
	npTabQueue
	npTabWall
)

// npTabs 是五个页签。
var npTabs = []string{"歌词", "律动", "分析", "待播清单", "选歌"}

// 律动页风格（0流光 1云阶 2倾诉）。
var npStageStyles = []string{"流光", "云阶", "倾诉"}

// npFallbackGradient 返回无 GPU 时的两段深色渐层（由封面色派生）。
func npFallbackGradient(accent ui.Color) (top, foot ui.Color) {
	h, s, _ := hsv(float64(accent.R)/255, float64(accent.G)/255, float64(accent.B)/255)
	if s > 0.12 {
		s = min(max(s*1.2, 0.4), 0.6)
	}
	return hsvColor(h, s, 0.28), hsvColor(h, s, 0.12)
}

// npAccent 是当前曲目主色；没有封面时退回中性深色。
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
	if !s.hasPlaying {
		s.notice = "先播放一首歌，再打开播放页"
		s.refresh()
		return
	}
	s.npOpen = !s.npOpen
	if s.npOpen {
		s.npClosing = false
		s.npLastFrame = time.Time{}
		s.npLyricAt = -999
		s.npCountsSong = ""
	}
	s.refresh()
}

func (s *Shell) closeNowPlaying() {
	if !s.npOpen || s.npClosing {
		return
	}
	if motionEnabled {
		s.npClosing = true
		s.refresh()
		return
	}
	s.npOpen = false
	player.SetAnalyzing(false)
	s.refresh()
}

// setNpTab 切到第 i 个页签；离开分析页时关闭分析测量。
func (s *Shell) setNpTab(i int) {
	if i < 0 || i >= len(npTabs) {
		return
	}
	s.npTab = i
	if i != npTabAnalysis {
		player.SetAnalyzing(false)
	}
	s.refresh()
}

// playerDuration 只读当前时长；nil player 返回 0。
func (s *Shell) playerDuration() time.Duration {
	if s.player == nil {
		return 0
	}
	return s.player.Duration()
}

// npPlaying 报告是否在播放。
func (s *Shell) npPlaying() bool { return s.player != nil && s.player.Playing() }

// npStepBackdrop 推进背景漂移（播放时）并更新低频。
func (s *Shell) npStepBackdrop(c *ui.Context, accent ui.Color) {
	now := c.Now()
	playing := s.npPlaying()
	if !s.npLastFrame.IsZero() && playing {
		dt := now.Sub(s.npLastFrame).Seconds()
		if dt > 0 && dt < 0.5 {
			s.npDrift += dt
		}
	}
	s.npLastFrame = now
	// 低频驱动场景呼吸；没有分析数据就慢慢平复。
	target := float32(0)
	if an, ok := s.npAnalysis(); ok {
		target = an.Low
		for _, v := range an.L[:6] {
			target = max(target, v)
		}
	}
	s.npBass += (target - s.npBass) * 0.2
}

// npAnalysis 读当前曲目的分析（若 player 支持且已测量）。
func (s *Shell) npAnalysis() (player.Analysis, bool) {
	if a, ok := s.player.(interface {
		Analysis() (player.Analysis, bool)
	}); ok {
		return a.Analysis()
	}
	return player.Analysis{}, false
}

// npAnalyzer 返回分析读法接口；*player.Player 天然满足。
func (s *Shell) npAnalyzer() (npAnalyzer, bool) {
	a, ok := s.player.(npAnalyzer)
	return a, ok
}

// npEnsureCounts 拉当前曲目的收藏态与收藏/评论数（每首一次）。
func (s *Shell) npEnsureCounts() {
	if !s.hasPlaying {
		return
	}
	id := s.nowPlaying.ID
	if s.npCountsSong == id {
		return
	}
	s.npCountsSong = id
	if s.deps.FavoriteState == nil && s.deps.FavoriteCount == nil && s.deps.CommentCount == nil {
		s.npLiked, s.npFavKnown = false, false
		return
	}
	s.npCountsGen++
	gen := s.npCountsGen
	song := s.nowPlaying
	mixID, _ := parseMixSongID(song.ID)
	favState, favCount, cCount := s.deps.FavoriteState, s.deps.FavoriteCount, s.deps.CommentCount
	go func() {
		liked, known := false, false
		if favState != nil {
			if l, k, err := favState(context.Background(), song); err == nil {
				liked, known = l, k
			}
		}
		var fc, cc uint64
		if favCount != nil && mixID != 0 {
			if v, err := favCount(context.Background(), mixID); err == nil {
				fc = v
			}
		}
		if cCount != nil && song.Hash != "" {
			if v, err := cCount(context.Background(), song.Hash); err == nil {
				cc = v
			}
		}
		s.update(func() {
			if gen != s.npCountsGen {
				return
			}
			s.npLiked, s.npFavKnown = liked, known
			s.npFavCount, s.npCommentCnt = fc, cc
			s.npCountsAt = time.Now()
		})
	}()
}

// npToggleFavorite 切换红心（写默认收藏歌单）。
func (s *Shell) npToggleFavorite() {
	if s.npFavBusy {
		return
	}
	if !s.loggedIn {
		s.notice = "登录后才能收藏"
		s.refresh()
		return
	}
	toggle := s.deps.ToggleFavorite
	if toggle == nil {
		s.notice = "未接入收藏服务"
		s.refresh()
		return
	}
	song := s.nowPlaying
	s.npFavBusy = true
	go func() {
		liked, err := toggle(context.Background(), song)
		s.update(func() {
			s.npFavBusy = false
			if err != nil {
				s.notice = "收藏操作失败：" + briefReason(err)
				s.refresh()
				return
			}
			s.npLiked = liked
			if liked {
				s.npFavCount++
			} else if s.npFavCount > 0 {
				s.npFavCount--
			}
			s.refresh()
		})
	}()
}

// npDislike 只在私人 FM 曲目上「不喜欢」（走现有 FM garbage 链路）。
func (s *Shell) npDislike() {
	if s.deps.PersonalFMGarbage == nil || !s.hasPlaying {
		return
	}
	idx := -1
	for i := range s.fmTracks {
		if s.fmTracks[i].Song.ID == s.nowPlaying.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.notice = "「不喜欢」只对私人 FM 曲目可用"
		s.refresh()
		return
	}
	track := s.fmTracks[idx]
	var playtimeMS uint64
	if s.player != nil {
		if pos := s.player.Position(); pos > 0 {
			playtimeMS = uint64(pos.Milliseconds())
		}
	}
	garbage := s.deps.PersonalFMGarbage
	go func() {
		err := garbage(context.Background(), track, playtimeMS)
		s.update(func() {
			if err != nil {
				s.notice = "操作失败：" + briefReason(err)
			} else {
				s.notice = "已标记不喜欢"
				s.nextSong()
			}
			s.refresh()
		})
	}()
}

func joinArtists(artists []domain.ArtistRef) string {
	names := make([]string, 0, len(artists))
	for _, a := range artists {
		if strings.TrimSpace(a.Name) != "" {
			names = append(names, a.Name)
		}
	}
	return strings.Join(names, " / ")
}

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

	ui.Overlay(c, func() {
		root := ui.Box(c.Key("now-playing")).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.Hex("#0b0b0d")).TextColor(white)
		root.Draw(func(p *ui.Painter, r ui.Rect) {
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
		if s.npClosing && !motionEnabled {
			s.npOpen, s.npClosing = false, false
			player.SetAnalyzing(false)
			return
		}
		if motionEnabled {
			target := float32(1)
			if s.npClosing {
				target = 0
			}
			k := root.AnimateTo("np-open", target, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut})
			root.Opacity(0.08 + 0.92*k)
			if s.npClosing && k <= 0.02 {
				s.npOpen, s.npClosing = false, false
				player.SetAnalyzing(false)
				return
			}
			if s.npClosing && k > 0.02 || !s.npClosing && k < 0.999 {
				c.After(16 * time.Millisecond)
			}
		}
		open := root.Hovered()
		if open {
			s.npLastMove = c.Now()
			s.npCalm = false
		} else if !s.npLastMove.IsZero() && c.Now().Sub(s.npLastMove) > 2500*time.Millisecond {
			s.npCalm = true
		}
		root.Children(func() {
			s.npTopBar(c, white)
			if !s.npCalm {
				s.npTabsBar(c, w, white)
			}
			if s.npComments {
				// 评论抽屉占右侧，主体让出宽度。
				s.npCommentDrawer(c, w, h, white)
			}
			bodyW := w
			if s.npComments {
				bodyW = w - npDrawerW(w)
			}
			ui.Box(c.Key("np-body")).Absolute().Left(0).Top(96).Width(bodyW).Height(h - 96).
				Children(func() {
					s.npBody(c, pos, accent, bodyW, h, white)
				})
		})
	})
}

// npDrawerW 是评论抽屉宽度。
func npDrawerW(w float32) float32 { return min(380, w*0.34) }

// npTopBar 是顶栏：收起、标题、场景胶囊、评论。
func (s *Shell) npTopBar(c *ui.Context, white ui.Color) {
	ui.Row(c).Absolute().Left(0).Top(0).FillWidth().Height(52).Padding(10, 20).
		AlignItems(ui.Center).Gap(10).Children(func() {
		if iconButtonColor(c, iconChevronDown, "收起播放页", "收起播放页", white).Clicked() {
			s.closeNowPlaying()
		}
		ui.Spacer(c).Grow(1)
		scene := "背景 · " + npSceneAllLabels()[s.npBackground]
		b := pillButton(c, iconNote, scene, white.Alpha(0.14), white)
		if b.Clicked() {
			bd := b.Bounds()
			s.npSceneMenu(c, bd.X, bd.Y+bd.H+4)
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

// npSceneAllLabels 是八景 + 封面静态背景的名称。
func npSceneAllLabels() []string {
	return append(append([]string{}, npSceneLabels...), "封面")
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
	// 律动页：页签右侧「律动效果」。
	if s.npTab == npTabStage {
		ui.Box(c).Absolute().Left(x + total + 16).Top(58).Children(func() {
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
		s.npQueuePane(c, white)
	case npTabWall:
		s.npWallPane(c, w, h, white)
	default:
		s.npLyricsPane(c, pos, accent, w, h, white)
	}
}

// npLyricsPane：左列大封面/标题/计数/更多/进度/控件/音量，右列逐字歌词。
func (s *Shell) npLyricsPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	song := s.nowPlaying
	side := min(npSideMax(w), w*0.32)
	if side < 240 {
		side = min(240, w*0.4)
	}
	padX := max(float32(40), w*0.05)
	ui.Row(c).FillWidth().FillHeight().Padding(0, padX, 24, padX).Gap(max(float32(40), w*0.04)).
		AlignItems(ui.Stretch).Children(func() {
		// 左列。
		ui.Column(c).Width(side).Justify(ui.Center).Gap(14).Children(func() {
			cover := min(side, h*0.42)
			s.coverElem(c, song.CoverURL, cover, cover, CoverCard)
			ui.Text(c, songTitle(song)).FontSize(22).FontWeight(700).SingleLine().MaxLines(2).Wrap()
			ui.Text(c, joinArtists(song.Artists)).FontSize(14).TextColor(white.Alpha(0.62)).SingleLine()
			// 计数与操作。
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				s.npHeart(c, white)
				ui.Text(c, "收藏 "+countLabel(s.npFavCount)).FontSize(12).TextColor(white.Alpha(0.66))
				if ui.ButtonBase(c).Padding(0).Label("评论").Children(func() {
					ui.Text(c, "评论 "+countLabel(s.npCommentCnt)).FontSize(12).TextColor(white.Alpha(0.66))
				}).Clicked() {
					s.openNpComments()
				}
				if iconButtonColor(c, iconMore, "更多", "更多", white.Alpha(0.7)).Clicked() {
					bd := ui.Rect{}
					s.openSongInfo(song)
					_ = bd
				}
			})
			if !s.npCalm {
				s.npScrub(c, pos, accent, white)
				s.npTransport(c, white)
				s.npVolume(c, white)
			}
		})
		// 右列逐字歌词。
		ui.Column(c).Grow(1).Basis(0).Children(func() {
			s.npLyricColumn(c, pos, accent, h, white)
		})
	})
}

// npHeart 画红心按钮。
func (s *Shell) npHeart(c *ui.Context, white ui.Color) {
	label := "♡ 收藏"
	col := white.Alpha(0.75)
	if s.npLiked {
		label = "♥ 已收藏"
		col = ui.Hex("#ff5b6e")
	}
	if s.npFavBusy {
		label = "收藏中…"
	}
	b := ui.ButtonBase(c).Padding(0, 4).Radius(8).Label("收藏").Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(col)
	})
	if b.Hovered() {
		b = b.Background(white.Alpha(0.08))
	}
	if b.Clicked() {
		s.npToggleFavorite()
	}
}

// npScrub 画进度条（可拖动 seek）。
func (s *Shell) npScrub(c *ui.Context, pos time.Duration, accent, white ui.Color) {
	dur := s.playerDuration()
	hi := dur.Seconds()
	if hi <= 0 {
		hi = 1
	}
	if !s.seeking {
		s.seekValue = clampF(float64(pos.Seconds()), 0, hi)
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		shown := pos
		if s.seeking {
			shown = time.Duration(s.seekValue * float64(time.Second))
		}
		ui.Text(c, formatClock(shown)).FontSize(11).TextColor(white.Alpha(0.6))
		seek := ui.Slider(c, &s.seekValue, 0, hi).Grow(1)
		if seek.Dragging() || seek.Changed() {
			s.seeking = true
		}
		if s.seeking && !seek.Dragging() {
			if s.player != nil && dur > 0 {
				s.player.Seek(time.Duration(s.seekValue * float64(time.Second)))
			}
			s.seeking = false
		}
		ui.Text(c, formatClock(dur)).FontSize(11).TextColor(white.Alpha(0.6))
	})
}

// npTransport 画播放控件。
func (s *Shell) npTransport(c *ui.Context, white ui.Color) {
	ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(18).Children(func() {
		if iconButtonColor(c, iconModeLoop, s.currentPlayMode(), "切换播放模式", white).Clicked() {
			s.cyclePlayMode()
		}
		if iconButtonColor(c, iconPrev, "上一首", "上一首", white).Clicked() {
			s.prevSong()
		}
		if accentPlayButton(c, s.npPlaying(), 52).Clicked() {
			s.togglePlay()
		}
		if iconButtonColor(c, iconNext, "下一首", "下一首", white).Clicked() {
			s.nextSong()
		}
		if s.deps.PersonalFMGarbage != nil && s.page == pagePersonalFM {
			if iconButtonColor(c, iconClose, "不喜欢", "不喜欢（私人 FM）", white.Alpha(0.7)).Clicked() {
				s.npDislike()
			}
		}
	})
}

// npVolume 画音量。
func (s *Shell) npVolume(c *ui.Context, white ui.Color) {
	ui.Row(c).FillWidth().Justify(ui.Center).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconVolume).Size(14, 14).TextColor(white.Alpha(0.7))
		vol := ui.Slider(c, &s.volume, 0, 1).MaxWidth(140)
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

// npLyricColumn 是右列滚动逐字歌词。
func (s *Shell) npLyricColumn(c *ui.Context, pos time.Duration, accent ui.Color, h float32, white ui.Color) {
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "暂无歌词").FontSize(BodySize).TextColor(white.Alpha(0.45))
		})
		return
	}
	cur := s.lyricIndexAt(pos)
	if cur != s.npLyricAt {
		s.npLyricAt = cur
	}
	scroll := ui.Scroll(c).Grow(1).TrackScroll(&s.npLyricScroll).Padding(h*0.3, 8, h*0.3, 8)
	var active ui.Element
	haveActive := false
	scroll.Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			for i := range s.lyricDoc.Lines {
				i := i
				line := s.lyricDoc.Lines[i]
				on := i == cur
				col := white.Alpha(0.28)
				size := float32(24)
				weight := 700
				var spans []ui.Span
				if on {
					col = white
					size = 30
					weight = 800
					sung, unsung := lyricLineSpans(line, pos)
					sung, unsung = s.convertText(sung), s.convertText(unsung)
					hasWords := len(line.Words) > 0
					if hasWords {
						spans = []ui.Span{
							{Text: sung, Color: accent.Mix(white, 0.4), Weight: 800},
							{Text: unsung, Color: white, Weight: 800},
						}
					}
				}
				b := ui.ButtonBase(c).Padding(8, 12).Radius(12).AlignItems(ui.Start).Label(s.convertText(line.Text))
				if b.Hovered() && !on {
					b = b.Background(white.Alpha(0.06))
				}
				b.Children(func() {
					if len(spans) > 0 {
						ui.RichText(c, spans...).FontSize(size).FontWeight(weight).Wrap()
					} else {
						ui.Text(c, s.convertText(line.Text)).FontSize(size).FontWeight(weight).
							TextColor(col).Wrap()
					}
				})
				if b.Clicked() && s.player != nil {
					s.player.Seek(line.At)
				}
				if on {
					active = b
					haveActive = true
				}
			}
		})
	})
	// 跟随播放：把当前行缓动到视口约三分之一处（云母歌词的自动下滑）。
	if haveActive {
		box := scroll.LayoutBounds()
		lb := active.LayoutBounds()
		if box.H > 0 && lb.H > 0 {
			target := lb.Y - box.Y + s.npLyricScroll.Y - box.H*0.32
			target = max(0, target)
			if s.npLyricScroll.MaxY > 0 {
				target = min(target, s.npLyricScroll.MaxY)
			}
			if diff := target - s.npLyricScroll.Y; npAbs32(diff) > 0.5 {
				s.npLyricScroll.Y += diff * 0.28
				c.After(16 * time.Millisecond)
			} else {
				s.npLyricScroll.Y = target
			}
		}
	}
	// 下一行到来时重建（高亮/滚动）。
	if s.npPlaying() && cur >= 0 && cur+1 < len(s.lyricDoc.Lines) {
		if wait := s.lyricDoc.Lines[cur+1].At - pos; wait > 0 {
			c.After(min(wait+20*time.Millisecond, 250*time.Millisecond))
		}
	}
}

// npQueuePane 是待播清单：整队列列表，当前行高亮、点击切歌。
func (s *Shell) npQueuePane(c *ui.Context, white ui.Color) {
	ui.Column(c).FillWidth().FillHeight().Padding(24, max(float32(40), 0), 24, max(float32(40), 0)).Children(func() {
		if s.queue == nil || s.queue.Len() == 0 {
			cloudyEmpty(c, "队列为空：先播放一首歌")
			return
		}
		items := s.queue.Items()
		ui.Text(c, "待播清单 · "+strconv.Itoa(len(items))).FontSize(SectionSize).FontWeight(700).TextColor(white)
		rows := mapRows(items)
		s.trackRows(c, c.Theme(), &s.queueList, rows, true)
	})
}

// countLabel 把计数格式化成 0 / N / N万。
func countLabel(n uint64) string {
	if n == 0 {
		return "0"
	}
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return strconv.FormatUint(n, 10)
}

// openNpComments 打开评论抽屉并加载当前曲目评论。
func (s *Shell) openNpComments() {
	if !s.hasPlaying {
		return
	}
	mixID, ok := parseMixSongID(s.nowPlaying.ID)
	if !ok {
		s.notice = "这首歌没有可用的评论标识"
		s.refresh()
		return
	}
	s.npComments = true
	if s.songInfoSongID != mixID || len(s.comments) == 0 {
		s.songInfoSongID = mixID
		s.loadComments(mixID)
	}
	s.refresh()
}

// npCommentDrawer 是右侧评论抽屉：读一页 + 发 + 回复 + 删除（二次确认）。
func (s *Shell) npCommentDrawer(c *ui.Context, w, h float32, white ui.Color) {
	dw := npDrawerW(w)
	ui.Box(c.Key("np-drawer")).Absolute().Right(0).Top(52).Width(dw).Height(h - 52).
		Background(ui.RGBA(12, 12, 16, 0.72)).Children(func() {
		ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				title := "评论"
				if s.commentTotal > 0 {
					title = "评论 · " + strconv.FormatUint(s.commentTotal, 10)
				}
				ui.Text(c, title).FontSize(16).FontWeight(700).TextColor(white).Grow(1)
				if iconButtonColor(c, iconClose, "关闭评论", "关闭评论", white.Alpha(0.8)).Clicked() {
					s.npComments = false
					s.refresh()
				}
			})
			ui.Box(c).Grow(1).Children(func() {
				s.npCommentList(c, white)
			})
			s.npCommentComposer(c, white)
		})
	})
}

// npCommentList 是评论列表（滚动）。
func (s *Shell) npCommentList(c *ui.Context, white ui.Color) {
	if stateView(c, s.commentState, s.commentErr, "还没有评论，来发第一条吧", stateViewText{
		loading:     "评论加载中…",
		errorMsg:    "评论加载失败：" + s.commentErr,
		unavailable: s.commentErr,
	}) {
		return
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for _, row := range s.comments {
				comment := row
				name := comment.UserName
				if name == "" {
					name = "匿名用户"
				}
				ui.Column(c).FillWidth().Gap(3).Padding(8).Radius(10).
					Background(white.Alpha(0.05)).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, name).FontSize(12).FontWeight(600).TextColor(white.Alpha(0.9)).MaxLines(1)
						if comment.CreatedAt != "" {
							ui.Text(c, comment.CreatedAt).FontSize(10).TextColor(white.Alpha(0.45)).MaxLines(1)
						}
					})
					if strings.TrimSpace(comment.ParentContent) != "" {
						ui.Text(c, "回复："+comment.ParentContent).FontSize(11).
							TextColor(white.Alpha(0.5)).MaxLines(1)
					}
					ui.Text(c, comment.Content).FontSize(13).TextColor(white.Alpha(0.88)).Wrap()
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						if comment.ReplyCount != nil && *comment.ReplyCount > 0 {
							ui.Text(c, strconv.FormatUint(*comment.ReplyCount, 10)+" 回复").
								FontSize(10).TextColor(white.Alpha(0.45))
						}
						if s.commentDeleteID == comment.ID {
							ui.Text(c, "确认删除？").FontSize(10).TextColor(white.Alpha(0.6))
							if s.commentBusy {
								return
							}
							if dangerButton(c, "删除").Clicked() {
								s.confirmDelete()
							}
							if pillButton(c, nil, "取消", white.Alpha(0.1), white).Clicked() {
								s.cancelDelete()
							}
							return
						}
						if s.commentBusy {
							return
						}
						if s.deps.ReplyComment != nil && s.commentsResourceID != "" {
							if pillButton(c, nil, "回复", white.Alpha(0.1), white).Clicked() {
								s.beginReply(comment)
								s.refresh()
							}
						}
						if comment.Mine && s.deps.DeleteComment != nil && s.commentsResourceID != "" {
							if pillButton(c, nil, "删除", white.Alpha(0.1), white).Clicked() {
								s.requestDelete(comment.ID)
							}
						}
					})
				})
			}
			if s.commentHasMore || s.commentLoadingMore {
				ui.Row(c).FillWidth().Justify(ui.Center).Padding(4, 4).Children(func() {
					if s.commentLoadingMore {
						ui.Text(c, "加载中…").FontSize(11).TextColor(white.Alpha(0.5))
					} else if pillButton(c, nil, "加载更多", white.Alpha(0.1), white).Clicked() {
						s.loadMoreComments()
					}
				})
			}
		})
	})
}

// npCommentComposer 是回复/发表输入框。
func (s *Shell) npCommentComposer(c *ui.Context, white ui.Color) {
	if !s.loggedIn {
		ui.Text(c, "登录后才能发表评论").FontSize(11).TextColor(white.Alpha(0.5))
		return
	}
	if s.commentReplyActive {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			target := s.commentReplyTarget
			label := "回复 " + target.UserName + "："
			ui.Text(c, label).FontSize(11).TextColor(white.Alpha(0.55))
			ui.Row(c).Gap(6).Children(func() {
				in := ui.TextInput(c, &s.commentReplyInput).Placeholder("写下你的回复…").Label("回复内容").Grow(1)
				submit := primaryButton(c, "发送回复").Clicked() || in.Submitted()
				if s.commentBusy {
					return
				}
				if submit {
					s.submitReply()
				}
				if iconButtonColor(c, iconClose, "取消回复", "取消回复", white.Alpha(0.7)).Clicked() {
					s.cancelReply()
				}
			})
		})
		return
	}
	ui.Row(c).Gap(6).Children(func() {
		in := ui.TextInput(c, &s.commentInput).Placeholder("写评论…").Label("评论内容").Grow(1)
		submit := primaryButton(c, "发送").Clicked() || in.Submitted()
		if s.commentBusy {
			return
		}
		if submit {
			s.submitComment()
		}
	})
}

// npSideMax 是封面列最大宽。
func npSideMax(w float32) float32 { return min(w*0.34, 540) }
