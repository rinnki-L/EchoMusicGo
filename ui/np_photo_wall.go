package ui

// 照片墙播放页皮肤（对齐上游 PhotoWall，按 Cloudy 设计系统等价实现）。
//
// 整页把播放队列铺成一墙封面：可拖动、滚轮平移，按住 Ctrl 滚轮缩放，播放时
// 缓慢自动漂移（「漫游」）；单击封面切到那首，右键弹出漫游设置（回到正在播放 /
// 自动漂移开关 / 卡片尺寸）。当前曲高亮并显示歌名。上游的透视/倾斜和丝滑动效
// 在这里按 Cloudy 平面风格简化，不追求 QML 像素级一致。

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// 照片墙卡片基准尺寸（按「小/中/大」三档），实际尺寸再乘 zoom。
var pwCardSizes = []float32{104, 128, 156}

const pwGap = 14

// photoWallState 是照片墙皮肤的手势与漂移状态（每 Shell 一份，进程内保存）。
type photoWallState struct {
	off       ui.Point // Draggable 的停靠偏移
	pan       ui.Point // 额外的平移（与 off 相加）
	shown     ui.Point // 上一帧 Draggable 显示的位置
	track     string   // 墙上次对准的歌曲 ID
	zoom      float32  // 缩放 0.6..1.8
	cardSize  int      // 0 小 / 1 中 / 2 大
	drift     bool     // 自动漂移是否开启
	speed     float32  // 漂移速度倍率
	dirX      float32  // 漂移方向（单位向量）
	dirY      float32
	lastFrame time.Time
}

// ensure 初始化缺省值（首次进入时）。
func (st *photoWallState) ensure() {
	if st.zoom <= 0 {
		st.zoom = 1
	}
	if st.speed <= 0 {
		st.speed = 1
		st.drift = true
	}
	if st.dirX == 0 && st.dirY == 0 {
		st.dirX, st.dirY = 0.6, 0.35
		if n := float32(math.Hypot(float64(st.dirX), float64(st.dirY))); n > 0 {
			st.dirX, st.dirY = st.dirX/n, st.dirY/n
		}
	}
	if st.cardSize < 0 || st.cardSize >= len(pwCardSizes) {
		st.cardSize = 1
	}
}

// pwLayout 是某一帧照片墙的卡片尺寸、行列与可拖范围。
type pwLayout struct {
	tile, gap, pitch float32
	cols, rows       int
	bounds           ui.Rect
}

// pwLay 在 w×h 区域里排 n 张封面：长队列排成比区域更宽更长的墙，短队列居中。
func pwLay(n int, w, h, top, foot, tile, gap float32) pwLayout {
	pitch := tile + gap
	const pad = float32(40)
	fit := max(1, int((w-2*pad+gap)/pitch))
	cols := max(1, min(n, fit))
	rows := (n + cols - 1) / cols
	cw := float32(cols)*pitch - gap
	ch := float32(rows)*pitch - gap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return pwLayout{tile: tile, gap: gap, pitch: pitch, cols: cols, rows: rows, bounds: b}
}

func (l pwLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

func (l pwLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * l.pitch, Y: float32(i/l.cols) * l.pitch}
}

// centre 返回把第 i 张封面放到区域中间的偏移。
func (l pwLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - l.tile/2, Y: (top+h-foot)/2 - at.Y - l.tile/2})
}

// npPhotoWallPane 画照片墙皮肤。
func (s *Shell) npPhotoWallPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	if s.queue == nil || s.queue.Len() == 0 {
		cloudyEmpty(c, "队列为空：先播放一首歌")
		return
	}
	items := s.queue.Items()
	cur := s.queue.Index()
	if s.queue.Detached() {
		cur = -1
	}
	// 照片墙图源：队列封面之外，把当前歌手的 images_audio 图片作为装饰瓦片
	// 追加在末尾（不可点击、不参与播放）。playable 记录真正可播放的队列数。
	playable := len(items)
	for _, img := range s.xSongImages {
		if img == "" {
			continue
		}
		items = append(items, domain.SearchSong{SongSummary: domain.SongSummary{CoverURL: img}})
	}
	st := &s.npPhotoWall
	st.ensure()
	tile := pwCardSizes[st.cardSize] * st.zoom
	const top, foot = float32(56), float32(112)
	l := pwLay(len(items), w, h, top, foot, tile, pwGap)
	playing := s.npPlaying()
	still := !playing || c.Preferences().ReduceMotion || s.motionLevel == motionOff

	// 首次进入（或换歌）把当前曲放到中间。
	if st.track != s.nowPlaying.ID {
		if st.track == "" || cur < 0 || !pwShows(l, cur, addPoint(st.shown, st.pan), w, h, top, foot) {
			if cur >= 0 {
				st.off = subPoint(l.centre(cur, w, h, top, foot), st.pan)
			}
		}
		st.track = s.nowPlaying.ID
	}

	area := ui.Box(c.Key("photo-wall")).Fill().Clip()
	area.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputScroll && ev.Mods&ui.Ctrl != 0:
			// Ctrl+滚轮缩放。
			d := float32(0.1)
			if ev.DY < 0 {
				d = 0.1
			} else if ev.DY > 0 {
				d = -0.1
			}
			st.zoom = clampF32(st.zoom+d, 0.6, 1.8)
			c.After(16 * time.Millisecond)
			return true
		case ev.Kind == ui.InputScroll:
			// 普通滚轮平移。
			st.off = st.shown
			at := addPoint(st.shown, st.pan)
			st.pan = subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), st.shown)
			c.After(16 * time.Millisecond)
			return true
		case ev.Kind == ui.InputPointerUp && ev.Button == 1:
			bd := area.Bounds()
			s.pwRoamMenu(c, bd.X+ev.X, bd.Y+ev.Y, accent, white)
			return true
		}
		return false
	})
	area.Children(func() {
		// 深色底，避免透明时露出背景太花。
		ui.Box(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, ui.RGBA(18, 19, 24, 0.72), 0)
			})

		bounds := l.bounds
		bounds.X -= st.pan.X
		bounds.Y -= st.pan.Y
		plane := ui.Box(c.Key("photo-wall-plane")).Absolute().Left(0).Top(0).
			Size(float32(l.cols)*l.pitch, float32(l.rows)*l.pitch).
			Translate(st.pan.X, st.pan.Y).
			Draggable(&st.off, ui.DraggableOptions{Bounds: &bounds, Rigid: true, Snap: func(p ui.Point) ui.Point { return p },
				Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond}}})
		st.shown = plane.DragOffset()
		at := addPoint(st.shown, st.pan)

		// 指针下的封面。
		hover := -1
		if px, py, over := plane.PointerPosition(); over && plane.Hovered() && !plane.Dragging() {
			col := int(math.Floor(float64(px / l.pitch)))
			row := int(math.Floor(float64(py / l.pitch)))
			i := row*l.cols + col
			if col >= 0 && col < l.cols && row >= 0 && i < playable &&
				px-float32(col)*l.pitch < tile && py-float32(row)*l.pitch < tile {
				hover = i
				plane.Cursor(ui.CursorPointer)
			}
		}

		// 只建看得见的行列。
		c0 := max(0, int(math.Floor(float64((-at.X)/l.pitch))))
		c1 := min(l.cols-1, int(math.Floor(float64((w-at.X)/l.pitch))))
		r0 := max(0, int(math.Floor(float64((-at.Y)/l.pitch))))
		r1 := min(l.rows-1, int(math.Floor(float64((h-at.Y)/l.pitch))))
		plane.Children(func() {
			for r := r0; r <= r1; r++ {
				for col := c0; col <= c1; col++ {
					i := r*l.cols + col
					if i >= len(items) {
						break
					}
					s.pwTile(c, &items[i], i, float32(col)*l.pitch, float32(r)*l.pitch, tile,
						i == cur, i == hover, accent, white)
				}
			}
		})
		if plane.Clicked() && hover >= 0 && hover != cur {
			s.jumpQueue(hover)
		}

		// 自动漂移：播放中且开启、未拖动时缓慢平移；碰边反向。
		if st.drift && playing && !still && !plane.Dragging() {
			now := c.Now()
			if !st.lastFrame.IsZero() {
				if dt := now.Sub(st.lastFrame).Seconds(); dt > 0 && dt < 0.5 {
					step := 26 * st.speed * float32(dt)
					next := addPoint(st.off, ui.Point{X: st.dirX * step, Y: st.dirY * step})
					clamped := l.clamp(next)
					if clamped.X != next.X {
						st.dirX = -st.dirX
					}
					if clamped.Y != next.Y {
						st.dirY = -st.dirY
					}
					st.off = clamped
				}
			}
			st.lastFrame = now
			c.After(33 * time.Millisecond)
		} else {
			st.lastFrame = c.Now()
		}
	})

	// 顶部：正在播放歌名。
	s.pwHeader(c, white)
	// 底部：进度 + 控件 + 音量。
	s.pwBottom(c, pos, accent, white)
	// 右下角：回到正在播放 + 缩放。
	s.pwControls(c, cur, w, h, foot, white)
}

// pwShows 报告第 i 张封面是否整张在区域内。
func pwShows(l pwLayout, i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+l.tile <= w && y >= top && y+l.tile <= h-foot
}

// pwTile 画一张封面卡片。
func (s *Shell) pwTile(c *ui.Context, song *domain.SearchSong, i int, x, y, tile float32, cur, hover bool, accent, white ui.Color) {
	card := ui.Box(c.Key(i)).Absolute().Left(x).Top(y).Size(tile, tile).Radius(14).Label(songTitle(*song))
	if cur {
		card = card.Shadow(0, 14, 30, -8, accent.Alpha(0.6))
	} else if hover {
		card = card.Shadow(0, 10, 22, -10, ui.RGBA(0, 0, 0, 0.6))
	}
	if hover && !cur {
		card.AnimatePose(ui.Pose{Scale: 1.05}, ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}})
	}
	card.Children(func() {
		ui.Box(c).Size(tile, tile).Radius(14).Children(func() {
			s.coverElem(c, song.CoverURL, tile, tile, CoverCard)
		})
		// 当前曲或悬停时底部渐变 + 歌名。
		if cur || hover {
			ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(14).Padding(8).Gap(1).
				Justify(ui.End).PassThrough().Children(func() {
				ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(14).PassThrough().
					Draw(func(p *ui.Painter, r ui.Rect) {
						p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
							{Color: ui.RGBA(0, 0, 0, 0), At: 0},
							{Color: ui.RGBA(0, 0, 0, 0.78), At: 1},
						}}, 14)
					})
				ui.Text(c, songTitle(*song)).FontSize(12).FontWeight(700).TextColor(white).SingleLine()
				if cur {
					ui.Text(c, "正在播放").FontSize(10).FontWeight(600).TextColor(accent.Alpha(0.95)).SingleLine()
				}
			})
		}
	})
}

// pwHeader 是顶部正在播放歌名。
func (s *Shell) pwHeader(c *ui.Context, white ui.Color) {
	song := s.nowPlaying
	ui.Row(c).Absolute().Left(0).Right(0).Top(0).Height(48).Padding(0, 24).Gap(10).
		AlignItems(ui.Center).PassThrough().Children(func() {
		ui.Text(c, "照片墙").FontSize(13).FontWeight(700).TextColor(white.Alpha(0.55))
		ui.Text(c, songTitle(song)).FontSize(14).FontWeight(700).TextColor(white).SingleLine().Shrink(1).MinWidth(0)
		if artists := joinArtists(song.Artists); artists != "" {
			ui.Text(c, artists).FontSize(12).TextColor(white.Alpha(0.5)).SingleLine()
		}
	})
}

// pwBottom 是底部进度、播放控件与音量。
func (s *Shell) pwBottom(c *ui.Context, pos time.Duration, accent, white ui.Color) {
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 96, 16, 96).Gap(6).
		PassThrough().Children(func() {
		s.npScrub(c, pos, accent, white)
		s.npTransport(c, white)
	})
}

// pwControls 是右下角的「回到正在播放」与缩放按钮。
func (s *Shell) pwControls(c *ui.Context, cur int, w, h, foot float32, white ui.Color) {
	st := &s.npPhotoWall
	ui.Row(c).Absolute().Right(24).Bottom(foot + 8).Gap(8).AlignItems(ui.Center).Children(func() {
		if pillButton(c, nil, "－", white.Alpha(0.14), white).Clicked() {
			st.zoom = clampF32(st.zoom-0.15, 0.6, 1.8)
			c.After(16 * time.Millisecond)
		}
		ui.Text(c, scaleLabel(st.zoom)).FontSize(11).TextColor(white.Alpha(0.7))
		if pillButton(c, nil, "＋", white.Alpha(0.14), white).Clicked() {
			st.zoom = clampF32(st.zoom+0.15, 0.6, 1.8)
			c.After(16 * time.Millisecond)
		}
		if cur >= 0 {
			if pillButton(c, iconNote, "回到正在播放", white.Alpha(0.14), white).Clicked() {
				l := pwLay(s.queue.Len(), w, h, 56, 112, pwCardSizes[st.cardSize]*st.zoom, pwGap)
				st.pan = ui.Point{}
				st.off = l.centre(cur, w, h, 56, 112)
				c.After(16 * time.Millisecond)
			}
		}
	})
}

// pwRoamMenu 是右键「漫游设置」菜单。
func (s *Shell) pwRoamMenu(c *ui.Context, x, y float32, accent, white ui.Color) {
	st := &s.npPhotoWall
	items := []cloudyMenuItem{
		{Label: "回到正在播放", Icon: iconNote, Do: func() {
			if cur := s.queue.Index(); cur >= 0 {
				w, h := c.Size()
				l := pwLay(s.queue.Len(), w, h, 56, 112, pwCardSizes[st.cardSize]*st.zoom, pwGap)
				st.pan = ui.Point{}
				st.off = l.centre(cur, w, h, 56, 112)
			}
			s.refresh()
		}},
		{Label: pwDriftLabel(st.drift), Icon: iconNote, Do: func() {
			st.drift = !st.drift
			s.refresh()
		}},
		{Label: "卡片尺寸：" + pwCardLabel(st.cardSize), Icon: iconNote, Do: func() {
			st.cardSize = (st.cardSize + 1) % len(pwCardSizes)
			s.refresh()
		}},
	}
	s.openCloudyMenu(x, y, items)
}

func pwDriftLabel(on bool) string {
	if on {
		return "自动漂移：开"
	}
	return "自动漂移：关"
}

func pwCardLabel(i int) string {
	switch i {
	case 0:
		return "小"
	case 2:
		return "大"
	default:
		return "中"
	}
}

func scaleLabel(z float32) string {
	return fmt.Sprintf("%.0f%%", z*100)
}

func clampF32(v, lo, hi float32) float32 { return max(lo, min(v, hi)) }
