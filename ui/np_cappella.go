package ui

// 「群唱」播放页皮肤：把定时歌词画成群聊消息流。
//
// 视觉对应 Folia cappella（AGPL-3.0，只读参考）的聊天式歌词：
//   - 每句歌词是一条消息，左右交错，短句可沿用上一位说话者；
//   - 当前句气泡最大、带高亮描边与阴影，文字随播放进度逐字点亮；
//   - 历史句缩小并降低不透明度，译文/音译作为气泡内副行；
//   - 头像只复用当前封面缩略图（右侧）与确定性圆形渐变色块（左侧），
//     不引入 Folia 的 avatar/emo 图片资源。
//
// 纯 Go + MyGo 绘制，配色取 Cloudy 主题 token（Accent/Surface/Text/Border），
// 不使用 React/CSS。布局在 np_cappella_layout.go，按 (lyricDoc, 宽度) 缓存。

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	cappellaFeedTop    float32 = 60
	cappellaFeedBottom float32 = 112
)

// cappellaState 是群唱皮肤的缓存与动画状态（每 Shell 一份）。
type cappellaState struct {
	doc       *LyricDoc
	width     float32
	layout    cappellaLayout
	hasLayout bool
	visible   []cappellaVisible

	focusSong  string
	focusIndex int
	focusAt    time.Time
}

// cappellaLayoutFor 按 (lyricDoc 指针, 整数宽度) 缓存布局。同一首歌、
// 同一宽度下每帧只做一次指针比较，不重建计划与尺寸。
func (s *Shell) cappellaLayoutFor(width float32) *cappellaLayout {
	st := &s.npCappella
	w := float32(int(width))
	if w < 1 {
		w = 1
	}
	var lines []LyricLine
	if s.lyricDoc != nil {
		lines = s.lyricDoc.Lines
	}
	if !st.hasLayout || st.doc != s.lyricDoc || st.width != w {
		st.layout = buildCappellaLayout(lines, w)
		st.doc = s.lyricDoc
		st.width = w
		st.hasLayout = true
	}
	return &st.layout
}

// npCappellaPane 画群唱皮肤。
func (s *Shell) npCappellaPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	t := c.Theme()
	ui.Box(c).Fill().Clip().Children(func() {
		// 背景：深色底 + 封面色光晕，与其它皮肤保持同一套 Now Playing 底色。
		ui.Box(c).Fill().PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			top, foot := npFallbackGradient(accent)
			p.FillGradient(r, ui.LinearGradient{Angle: 160, Stops: []ui.GradientStop{
				{Color: top, At: 0},
				{Color: foot, At: 1},
			}}, 0)
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: accent.Alpha(0.16), At: 0},
				{Color: ui.Transparent, At: 0.55},
			}}, 0)
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.Transparent, At: 0.62},
				{Color: ui.RGBA(0, 0, 0, 0.38), At: 1},
			}}, 0)
		})

		s.cappellaHeader(c, white, accent)
		feedHeight := max(float32(0), h-96-cappellaFeedTop-cappellaFeedBottom)
		ui.Box(c).Absolute().Left(0).Right(0).Top(cappellaFeedTop).Bottom(cappellaFeedBottom).Clip().
			Children(func() {
				s.cappellaFeed(c, pos, accent, w, feedHeight, t)
			})
		// 底部进度 + 控件，与 KTV 皮肤一致。
		ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 96, 16, 96).Gap(6).
			PassThrough().Children(func() {
			s.npScrub(c, pos, accent, white)
			s.npTransport(c, white)
		})
	})
}

// cappellaHeader 是顶部「群唱 · 歌曲名」条。
func (s *Shell) cappellaHeader(c *ui.Context, white, accent ui.Color) {
	song := s.nowPlaying
	ui.Row(c).Absolute().Left(0).Right(0).Top(14).Height(38).Padding(0, 28).Gap(9).
		AlignItems(ui.Center).PassThrough().Children(func() {
		ui.Box(c).Size(7, 7).Radius(3.5).Background(accent)
		ui.Text(c, "群唱").FontSize(15).FontWeight(700).TextColor(white)
		ui.Text(c, "·").FontSize(13).TextColor(white.Alpha(0.32))
		ui.Text(c, songTitle(song)).FontSize(14).FontWeight(600).TextColor(white.Alpha(0.78)).
			SingleLine().Grow(1).Basis(0)
		if artists := joinArtists(song.Artists); artists != "" {
			ui.Text(c, artists).FontSize(12).TextColor(white.Alpha(0.46)).SingleLine().MaxWidth(220)
		}
	})
}

// cappellaFeed 画消息列表。只把当前行及之前的历史句放进视口，
// 从当前行向前累计高度，超出可用高度就丢弃更早的消息。
func (s *Shell) cappellaFeed(c *ui.Context, pos time.Duration, accent ui.Color, w, feedHeight float32, t *ui.Theme) {
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		msg := "暂无歌词"
		switch s.lyricsState {
		case stateLoading:
			msg = "歌词加载中…"
		case stateError:
			msg = "歌词加载失败"
		}
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, msg).FontSize(BodySize).TextColor(ui.RGBA(255, 255, 255, 0.45))
		})
		return
	}
	layout := s.cappellaLayoutFor(w)
	st := &s.npCappella
	st.visible = appendCappellaVisible(st.visible, layout, s.lyricIndexAt(pos), feedHeight)
	if len(st.visible) == 0 {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "…").FontSize(BodySize).TextColor(ui.RGBA(255, 255, 255, 0.38))
		})
		return
	}
	ui.Column(c).Fill().Justify(ui.End).Gap(cappellaRowGap).
		Padding(4, layout.SidePad, 8, layout.SidePad).Children(func() {
		for i := range st.visible {
			v := &st.visible[i]
			s.cappellaMessageRow(c, v, pos, accent, t, layout.Avatar)
		}
	})
}

// cappellaBubbleColors 是一个气泡的配色。
type cappellaBubbleColors struct {
	background ui.Color
	border     ui.Color
	text       ui.Color
}

// cappellaBubblePalette 按 Cloudy 主题 token 派生气泡配色：
// 右侧（「我」）用 Accent，左侧群友用 Surface 混 Accent，并按头像序号取不同色调。
func cappellaBubblePalette(t *ui.Theme, plan *cappellaPlan, active bool) cappellaBubbleColors {
	if plan.Side == cappellaSideRight {
		bg := t.Accent.Mix(t.Surface, 0.10)
		border := t.Accent.Mix(ui.Hex("#ffffff"), 0.25).Alpha(0.55)
		if !active {
			bg = t.Accent.Mix(ui.Hex("#17171c"), 0.55).Alpha(0.94)
			border = t.Accent.Alpha(0.32)
		}
		return cappellaBubbleColors{background: bg, border: border, text: cappellaInk(bg)}
	}
	tone := float32(plan.Avatar%5) / 4
	// Now Playing 底色始终是深色，左侧气泡以主题 Surface 为基底重压暗，
	// 避免浅色主题下出现刺眼的浅灰气泡。
	bg := t.Surface.Mix(ui.Hex("#15151b"), 0.82).Mix(t.Accent, 0.10+0.20*tone)
	if active {
		bg = bg.Mix(t.Accent, 0.10)
	}
	border := t.Accent.Alpha(0.28)
	if active {
		border = t.Accent.Alpha(0.62)
	}
	return cappellaBubbleColors{background: bg, border: border, text: cappellaInk(bg)}
}

// cappellaInk 返回气泡底色上的可读文字色（深/浅底自动切换）。
func cappellaInk(bg ui.Color) ui.Color {
	lin := func(v uint8) float32 {
		x := float32(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return float32(math.Pow(float64((x+0.055)/1.055), 2.4))
	}
	lum := 0.2126*lin(bg.R) + 0.7152*lin(bg.G) + 0.0722*lin(bg.B)
	if lum > 0.46 {
		return ui.Hex("#17171b")
	}
	return ui.Hex("#ffffff")
}

// cappellaMessageRow 是一行消息：头像贴底，气泡在左/右。
func (s *Shell) cappellaMessageRow(c *ui.Context, v *cappellaVisible, pos time.Duration,
	accent ui.Color, t *ui.Theme, avatarSize float32) {
	plan := v.Plan
	right := plan.Side == cappellaSideRight
	row := ui.Row(c).FillWidth().Gap(cappellaAvatarGap).AlignItems(ui.End)
	if right {
		row = row.Justify(ui.End)
	}
	if !v.Active {
		row = row.Opacity(0.80)
	}
	row.Children(func() {
		if !right {
			s.cappellaAvatar(c, plan, false, avatarSize, accent)
		}
		s.cappellaBubble(c, plan, v.Active, pos, accent, t)
		if right {
			s.cappellaAvatar(c, plan, true, avatarSize, accent)
		}
	})
}

// cappellaAvatar 画圆形头像：右侧用当前封面缩略图，左侧用确定性渐变色块。
func (s *Shell) cappellaAvatar(c *ui.Context, plan *cappellaPlan, right bool, size float32, accent ui.Color) {
	box := ui.Box(c).Size(size, size).Radius(size/2).Clip().
		Shadow(0, 4, 10, -3, ui.RGBA(0, 0, 0, 0.42)).Border(1, ui.RGBA(255, 255, 255, 0.20))
	if right && s.nowPlaying.CoverURL != "" {
		box.Children(func() {
			s.coverElem(c, s.nowPlaying.CoverURL, size, size, CoverCircle)
		})
		return
	}
	c1, c2 := cappellaAvatarColors(plan.Avatar, accent)
	box.Children(func() {
		ui.Box(c).Size(size, size).Radius(size / 2).Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
				{Color: c1, At: 0},
				{Color: c2, At: 1},
			}}, size/2)
			p.Fill(ui.Rect{X: r.W * 0.18, Y: r.H * 0.14, W: r.W * 0.38, H: r.H * 0.38},
				ui.RGBA(255, 255, 255, 0.12), r.W*0.19)
		})
	})
}

// cappellaAvatarColors 从封面色与固定角色色板派生出两个渐变色。
// 色相按头像序号错开，保证同一首歌的群友头像稳定可区分。
func cappellaAvatarColors(index int, accent ui.Color) (ui.Color, ui.Color) {
	palette := [...]ui.Color{
		ui.Hex("#6c8cff"), // 蓝
		ui.Hex("#e07a5f"), // 珊瑚
		ui.Hex("#4fb286"), // 绿
		ui.Hex("#b07cff"), // 紫
		ui.Hex("#f2b134"), // 琥珀
	}
	base := palette[((index%len(palette))+len(palette))%len(palette)]
	c1 := accent.Mix(base, 0.72).Mix(ui.Hex("#ffffff"), 0.10)
	c2 := accent.Mix(base, 0.18).Mix(ui.Hex("#101014"), 0.45)
	return c1, c2
}

// cappellaBubble 画一个气泡（含当前句逐字点亮）。
func (s *Shell) cappellaBubble(c *ui.Context, plan *cappellaPlan, active bool, pos time.Duration,
	accent ui.Color, t *ui.Theme) {
	metrics := plan.Inactive
	fontSize := cappellaInactiveFontSize
	padX, padY := cappellaInactivePadX, cappellaInactivePadY
	if active {
		metrics = plan.Active
		fontSize = cappellaActiveFontSize
		padX, padY = cappellaActivePadX, cappellaActivePadY
	}
	palette := cappellaBubblePalette(t, plan, active)

	radii := []float32{16, 16, 16, 5}
	if plan.Side == cappellaSideRight {
		radii = []float32{16, 16, 5, 16}
	}
	bubble := ui.Box(c).Width(metrics.Width).Height(metrics.Height).Padding(padY, padX).
		Radius(radii...).Background(palette.background).Border(1, palette.border).Clip()
	if active {
		bubble = bubble.Shadow(0, 18, 46, -10, accent.Alpha(0.34))
	}
	// 新当前句轻微弹出（0.975→1），避免整块生硬替换。
	if active && motionEnabled {
		st := &s.npCappella
		now := c.Now()
		if st.focusSong != s.nowPlaying.ID || st.focusIndex != plan.Index {
			st.focusSong, st.focusIndex, st.focusAt = s.nowPlaying.ID, plan.Index, now
		}
		elapsed := now.Sub(st.focusAt)
		if elapsed < 0 {
			elapsed = 0
		}
		if elapsed < 360*time.Millisecond {
			k := float32(elapsed) / float32(360*time.Millisecond)
			k = 1 - (1-k)*(1-k)
			scale := 0.975 + 0.025*k
			bubble = bubble.Scale(scale, scale)
			c.After(16 * time.Millisecond)
		}
	}
	bubble = bubble.Cursor(ui.CursorPointer).Tooltip("跳到这句")
	bubble.OnClick(func() {
		if s.player != nil {
			s.player.Seek(plan.At)
			s.npLyricHold = time.Time{}
		}
	})

	bubble.Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			if active {
				revealed := cappellaRevealedRunes(plan.Text, plan.Words, plan.At, plan.End, pos)
				runes := []rune(plan.Text)
				if len(runes) == 0 {
					ui.Text(c, "…").FontSize(fontSize).TextColor(palette.text.Alpha(0.30))
				} else {
					spans := []ui.Span{
						{Text: string(runes[:revealed]), Color: palette.text, Weight: 600},
						{Text: string(runes[revealed:]), Color: palette.text.Alpha(0.24), Weight: 600},
					}
					ui.RichText(c, spans...).FontSize(fontSize).FontWeight(600).
						LineHeight(cappellaLineHeight).Wrap().MaxLines(metrics.PrimaryLines)
				}
				if s.npPlaying() && revealed < len(runes) {
					c.After(33 * time.Millisecond)
				}
			} else {
				ui.Text(c, plan.Text).FontSize(fontSize).FontWeight(500).
					TextColor(palette.text).LineHeight(cappellaLineHeight).Wrap().
					MaxLines(metrics.PrimaryLines)
			}
			secondarySize := max(float32(12), fontSize*0.62)
			if plan.Translation != "" {
				ui.Text(c, plan.Translation).FontSize(secondarySize).FontWeight(500).
					TextColor(palette.text.Alpha(0.64)).LineHeight(cappellaSecondaryHeight).Wrap().
					MaxLines(metrics.TranslationLines)
			}
			if plan.Romanization != "" {
				ui.Text(c, plan.Romanization).FontSize(secondarySize).FontWeight(500).
					TextColor(palette.text.Alpha(0.56)).LineHeight(cappellaSecondaryHeight).Wrap().
					MaxLines(metrics.RomanizationLines)
			}
		})
	})
}
