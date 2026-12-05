package ui

// 选歌页（Cloudy ui_wall.go / ui_wall_find.go 的移植，AGPL-3.0）：队列封面墙。
// 上方是正在播放（封面/歌名/歌手/当前与下一句歌词）；墙上的封面 112 px，
// 可按任意方向拖动/滚轮平移、甩出后滑行，点封面切歌；播放时整排缓慢摇摆，
// 当前曲加环与投影，指针下的封面浮起并显示歌名；搜索时匹配的封面发亮、
// 其余变暗，墙自动移到匹配项。
//
// 与参考的差异：没有玻璃模糊的顶/底霜层（用渐变压暗代替）；搜索框固定在
// 页签栏右侧而不是从图标展开；行摇摆用连续正弦而非 7 秒换向动画。

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// 墙的封面尺寸、间距与步进。
const (
	wallTile  = 112
	wallGap   = 14
	wallPitch = wallTile + wallGap
	wallDim   = 0.24 // 搜索时非匹配封面的不透明度
)

// wallState 是封面墙的偏移、当前歌与搜索。
type wallState struct {
	off   ui.Point // Draggable 停下的偏移
	pan   ui.Point // 触控板/滚轮额外平移
	shown ui.Point // 上一帧 Draggable 显示的偏移
	track string   // 墙上次对准的歌曲 ID
	find  wallFind
}

// wallLayout 是墙在区域内的列数、行数与可拖范围。
type wallLayout struct {
	cols, rows int
	bounds     ui.Rect
}

// layWall 在 w×h 区域里排 n 张封面：首行在 top 之下、末行在 foot 之上；
// 长队列排成比区域更宽更长的墙，由指针两个方向拖；短队列居中。
func layWall(n int, w, h, top, foot float32) wallLayout {
	const pad = 48
	fit := max(1, int((w-2*pad+wallGap)/wallPitch))
	cols := max(min(n, fit), int(math.Ceil(math.Sqrt(float64(n)*2.5))))
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	cw, ch := float32(cols)*wallPitch-wallGap, float32(rows)*wallPitch-wallGap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return wallLayout{cols: cols, rows: rows, bounds: b}
}

// clamp 把偏移限制在墙可停的范围内。
func (l wallLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

// cell 返回第 i 首歌封面的位置。
func (l wallLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * wallPitch, Y: float32(i/l.cols) * wallPitch}
}

// centre 返回把第 i 张封面放到区域中间的偏移。
func (l wallLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - wallTile/2, Y: (top+h-foot)/2 - at.Y - wallTile/2})
}

// shows 报告第 i 张封面是否整张在区域里。
func (l wallLayout) shows(i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+wallTile <= w && y >= top && y+wallTile <= h-foot
}

// wallFind 是封面墙的搜索。
type wallFind struct {
	query string
	at    int          // found 里的第几个
	shown int          // 墙上次对准的下标，-1 表示没有
	found []int        // 匹配的队列下标
	hit   map[int]bool // 匹配集合
	asked string
	n     int
}

// finding 报告是否正在用搜索区分封面。
func (f *wallFind) finding() bool { return strings.TrimSpace(f.query) != "" }

// search 重新计算匹配项；原来对准的那首若仍匹配就留在原处。
func (f *wallFind) search(items []domain.SearchSong) {
	q := strings.ToLower(strings.TrimSpace(f.query))
	if q == f.asked && len(items) == f.n {
		return
	}
	was := f.current()
	f.asked, f.n = q, len(items)
	f.found, f.hit, f.at = nil, map[int]bool{}, 0
	if q == "" {
		return
	}
	for i := range items {
		song := items[i]
		words := strings.ToLower(song.Title + " " + joinArtists(song.Artists))
		if song.AlbumTitle != nil {
			words += " " + strings.ToLower(*song.AlbumTitle)
		}
		if strings.Contains(words, q) {
			if i == was {
				f.at = len(f.found)
			}
			f.found = append(f.found, i)
			f.hit[i] = true
		}
	}
}

// current 返回墙正在对准的歌曲下标，-1 表示没有。
func (f *wallFind) current() int {
	if f.at < 0 || f.at >= len(f.found) {
		return -1
	}
	return f.found[f.at]
}

// step 在匹配项之间前后走，绕回。
func (f *wallFind) step(by int) {
	if n := len(f.found); n > 0 {
		f.at = (f.at + by + n) % n
	}
}

// npWallPane 画选歌页。
func (s *Shell) npWallPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	if s.queue == nil || s.queue.Len() == 0 {
		cloudyEmpty(c, "队列为空：先播放一首歌")
		return
	}
	s.ensureLyrics()
	items := s.queue.Items()
	cur := s.queue.Index()
	if s.queue.Detached() {
		cur = -1
	}
	songH := min(max(h*0.36, 200), 320)
	const frost, foot = float32(72), float32(112)
	wallY := songH - frost/2
	// 顶部霜层与底部控件压暗带。
	s.npWallScrims(c, wallY, w, h, frost, foot)
	// 墙本身。
	s.npWallArea(c, items, cur, wallY, w, h, frost, foot, accent, white)
	// 正在播放与底部控件压在最上面。
	s.npWallSong(c, songH, white)
	s.npWallBar(c, pos, accent, white)
}

// npWallArea 是墙的区域：平移、拖拽、甩动、悬停与点击。
func (s *Shell) npWallArea(c *ui.Context, items []domain.SearchSong, cur int, y, w, h, frost, foot float32, accent, white ui.Color) {
	ws := &s.npWall
	l := layWall(len(items), w, h-y, frost, foot)
	playing := s.npPlaying()
	still := !playing || c.Preferences().ReduceMotion || s.motionLevel == motionOff
	now := c.Now()

	// 搜索与对准：打开时对准当前曲，换歌时只在对不上时挪动。
	f := &ws.find
	f.search(items)
	target, recenter := cur, false
	if f.finding() {
		if i := f.current(); i >= 0 {
			target = i
			if i != f.shown {
				recenter = true
			}
			f.shown = i
		}
	} else {
		f.shown = -1
	}
	if ws.track != s.nowPlaying.ID {
		// 打开时把当前曲放到中间；之后换歌只在对不上时挪，不打扰用户拖到哪。
		if ws.track == "" || cur < 0 || !l.shows(cur, addPoint(ws.shown, ws.pan), w, h-y, frost, foot) {
			recenter = true
		}
		ws.track = s.nowPlaying.ID
	}
	if recenter && target >= 0 {
		ws.off = subPoint(l.centre(target, w, h-y, frost, foot), ws.pan)
	}

	area := ui.Box(c.Key("wall")).Absolute().Left(0).Right(0).Top(y).Bottom(0).Clip()
	area.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll {
			return false
		}
		ws.off = ws.shown
		at := addPoint(ws.shown, ws.pan)
		ws.pan = subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), ws.shown)
		c.After(16 * time.Millisecond)
		return true
	})
	area.Children(func() {
		bounds := l.bounds
		bounds.X -= ws.pan.X
		bounds.Y -= ws.pan.Y
		plane := ui.Box(c.Key("wall-plane")).Absolute().Left(0).Top(0).
			Size(float32(l.cols)*wallPitch, float32(l.rows)*wallPitch).
			Translate(ws.pan.X, ws.pan.Y).
			Draggable(&ws.off, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p },
				Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 800 * time.Millisecond}}})
		ws.shown = plane.DragOffset()
		at := addPoint(ws.shown, ws.pan)

		// 指针下的封面：在上一帧那一行显示的位置上找。
		hover := -1
		if px, py, over := plane.PointerPosition(); over && plane.Hovered() && !plane.Dragging() {
			row := int(math.Floor(float64(py / wallPitch)))
			sway := npRowSway(row, now, still)
			x := px - sway
			col := int(math.Floor(float64(x / wallPitch)))
			i := row*l.cols + col
			if row >= 0 && col >= 0 && col < l.cols && i < len(items) &&
				x-float32(col)*wallPitch < wallTile && at.Y+py > frost/2 && at.Y+py < h-y-foot {
				hover = i
				plane.Cursor(ui.CursorPointer)
			}
		}
		// 只建看得见、或差不多看得见的行列。
		c0 := max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch))))
		c1 := min(l.cols-1, int(math.Floor(float64((w-at.X+wallSway)/wallPitch))))
		r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
		r1 := min(l.rows-1, int(math.Floor(float64((h-y-at.Y)/wallPitch))))
		plane.Children(func() {
			for r := r0; r <= r1; r++ {
				if at.Y+float32(r)*wallPitch+wallTile < frost*0.1 {
					continue
				}
				row := ui.Box(c.Key(wallRowKey(r))).Absolute().Top(float32(r)*wallPitch).Left(0).
					Size(float32(l.cols)*wallPitch, wallTile)
				row.Translate(npRowSway(r, now, still), 0)
				row.Children(func() {
					for col := c0; col <= c1; col++ {
						i := r*l.cols + col
						if i >= len(items) {
							break
						}
						lift := float32(1)
						switch {
						case i == cur || (f.finding() && i == f.current()):
							lift = 1.08
						case i == hover && plane.Pressed():
							lift = 0.96
						case i == hover:
							lift = 1.04
						}
						look := wallLook{playing: i == cur, caption: i == hover, lift: lift}
						if f.finding() {
							look.match, look.at = f.hit[i], i == f.current()
							look.dim = !look.match && i != hover
							look.caption = look.caption || look.at
						}
						s.npWallTile(c, &items[i], i, float32(col)*wallPitch, look, accent, white)
					}
				})
			}
		})
		if plane.Clicked() && hover >= 0 && hover != cur {
			if f.finding() {
				f.query = ""
			}
			s.jumpQueue(hover)
		}
	})
	if !still {
		c.After(33 * time.Millisecond)
	}
}

// npWallSong 是墙上方正在播放的封面、歌名、歌手与当前/下一句歌词。
func (s *Shell) npWallSong(c *ui.Context, songH float32, white ui.Color) {
	song := s.nowPlaying
	size := songH - 48
	ui.Row(c.Key("wall-song")).Absolute().Left(0).Right(0).Top(0).Height(songH).
		Padding(0, 72).Gap(36).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		cover := ui.Box(c.Key("wall-cover")).Width(size).Height(size).Radius(14).
			Shadow(0, 24, 50, -12, ui.RGBA(0, 0, 0, 0.55))
		if !s.npPlaying() && motionEnabled {
			cover.AnimatePose(ui.Pose{Scale: 0.92}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
		}
		cover.Children(func() { s.coverElem(c, song.CoverURL, size, size, CoverCard) })
		ui.Column(c).Width(440).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, songTitle(song)).FontSize(26).FontWeight(800).LetterSpacing(-0.4).
					SingleLine().Shrink(1).MinWidth(0)
				s.npHeart(c, white, "")
				if iconButtonColor(c, iconMore, "更多", "歌曲资料", white.Alpha(0.7)).Clicked() {
					s.openSongInfo(song)
				}
			})
			ui.Text(c, joinArtists(song.Artists)).FontSize(14).TextColor(white.Alpha(0.6)).SingleLine()
			main, next := s.anLyricPair(s.playerPosition())
			if main == "" {
				return
			}
			ui.Text(c, main).FontSize(17).FontWeight(700).TextColor(white.Alpha(0.85)).MaxLines(2).
				Margin(14, 0, 0, 0)
			if next != "" {
				ui.Text(c, next).FontSize(14).FontWeight(600).TextColor(white.Alpha(0.38)).SingleLine()
			}
		})
	})
}

// npWallBar 是墙底部的进度与播放控件。
func (s *Shell) npWallBar(c *ui.Context, pos time.Duration, accent, white ui.Color) {
	ui.Column(c.Key("wall-bar")).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 48, 20, 48).Gap(8).
		Children(func() {
			s.npScrub(c, pos, accent, white)
			s.npTransport(c, white)
		})
}

// npWallScrims 画顶部霜层与底部压暗带，让封面在两者之间淡出。
func (s *Shell) npWallScrims(c *ui.Context, wallY, w, h, frost, foot float32) {
	top := ui.Box(c).Absolute().Left(0).Right(0).Top(wallY).Height(frost).PassThrough()
	top.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(10, 10, 14, 0.72), At: 0},
			{Color: ui.RGBA(10, 10, 14, 0), At: 1},
		}}, 0)
	})
	bottom := ui.Box(c).Absolute().Left(0).Right(0).Top(h - foot).Height(foot).PassThrough()
	bottom.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(10, 10, 14, 0), At: 0},
			{Color: ui.RGBA(10, 10, 14, 0.78), At: 1},
		}}, 0)
	})
}

// wallRowKey 标识墙的一行。
type wallRowKey int

// rowSway 是第 r 行此刻的横向偏移；相邻行方向相反。still 时为 0。
func npRowSway(r int, now time.Time, still bool) float32 {
	if still {
		return 0
	}
	period := float64(2 * wallSwayHalf)
	phase := math.Mod(float64(now.UnixNano())/1e9*2*math.Pi/period, 2*math.Pi)
	if r%2 != 0 {
		phase += math.Pi
	}
	return wallSway * float32(math.Sin(phase))
}

const wallSwayHalf = 7 * time.Second

// wallSway 是行左右摆动的幅度。
const wallSway = 36

// playerPosition 只读当前进度；nil player 返回 0。
func (s *Shell) playerPosition() time.Duration {
	if s.player == nil {
		return 0
	}
	return s.player.Position()
}

func addPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X + q.X, Y: p.Y + q.Y} }
func subPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X - q.X, Y: p.Y - q.Y} }

// npWallFindField 是页签栏右侧的队列搜索框。
func (s *Shell) npWallFindField(c *ui.Context, white ui.Color) {
	f := &s.npWall.find
	ui.Row(c).Fill().Radius(999).Padding(12, 6).Gap(6).AlignItems(ui.Center).
		Background(white.Alpha(0.1)).Clip().Children(func() {
		ui.Icon(c, iconSearch).Size(14, 14).TextColor(white.Alpha(0.65)).Shrink(0)
		// TextInputBase：不再自带主题底色、边框和圆角，玻璃药丸由外层 Row 负责，
		// 文字颜色按深色页面对齐，避免在深色面板里出现一块突兀的实心底。
		in := ui.TextInputBase(c, &f.query).Placeholder("搜索队列").Label("搜索这里的歌").
			FontSize(12).Grow(1).MinWidth(0).Padding(0, 2).
			TextColor(white.Alpha(0.92)).PlaceholderColor(white.Alpha(0.5))
		if f.finding() {
			txt := "没有找到"
			if n := len(f.found); n > 0 {
				txt = fmt.Sprintf("%d / %d", f.at+1, n)
			}
			ui.Text(c, txt).FontSize(11).TextColor(white.Alpha(0.5)).Shrink(0)
			if iconButtonColor(c, iconChevronUp, "上一首匹配", "上一个 (↑)", white.Alpha(0.6)).Clicked() {
				f.step(-1)
				s.refresh()
			}
			if iconButtonColor(c, iconChevronDown, "下一首匹配", "下一个 (↓)", white.Alpha(0.6)).Clicked() {
				f.step(1)
				s.refresh()
			}
		}
		if in.Submitted() {
			if i := f.current(); i >= 0 {
				f.query = ""
				s.jumpQueue(i)
			}
		}
	})
}
