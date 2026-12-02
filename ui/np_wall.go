package ui

// 选歌页（Cloudy ui_wall 的移植，AGPL-3.0）：队列封面墙，可滚动（拖动/惯性 +
// 滚轮）、点击播放、顶部搜索过滤。

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// wallState 是封面墙的滚动/拖拽与过滤状态。
type wallState struct {
	scroll  ui.ScrollState
	query   string
	drag    ui.Point
	velY    float32
	gliding bool
}

// npWallPane 画封面墙。
func (s *Shell) npWallPane(c *ui.Context, w, h float32, white ui.Color) {
	t := c.Theme()
	ui.Column(c).FillWidth().FillHeight().Padding(20, max(float32(40), w*0.05), 24, max(float32(40), w*0.05)).
		Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "选歌").FontSize(SectionSize).FontWeight(700).TextColor(white)
			ui.Spacer(c).Grow(1)
			ui.TextInput(c, &s.npWall.query).Placeholder("搜索队列…").Label("搜索队列").Width(220)
		})
		if s.queue == nil || s.queue.Len() == 0 {
			cloudyEmpty(c, "队列为空：先播放一首歌")
			return
		}
		items := s.queue.Items()
		cur := s.queue.Index()
		q := strings.ToLower(strings.TrimSpace(s.npWall.query))
		// 过滤，保留原队列下标。
		var shown []int
		for i := range items {
			if q == "" {
				shown = append(shown, i)
				continue
			}
			song := items[i]
			if strings.Contains(strings.ToLower(song.Title), q) ||
				strings.Contains(strings.ToLower(joinArtists(song.Artists)), q) {
				shown = append(shown, i)
			}
		}
		if len(shown) == 0 {
			cloudyEmpty(c, "没有匹配的歌曲")
			return
		}
		pad := max(float32(16), 16)
		card := float32(160)
		gap := float32(16)
		cols := max(2, int((w-2*max(float32(40), w*0.05)-pad)/(card+gap)))
		// 惯性滑动（松手后按速度继续，逐渐停下）。
		if s.npWall.gliding {
			s.npWall.scroll.Y += s.npWall.velY * 0.016
			s.npWall.velY *= 0.92
			if s.npWall.scroll.Y < 0 {
				s.npWall.scroll.Y, s.npWall.velY, s.npWall.gliding = 0, 0, false
			}
			if s.npWall.scroll.MaxY > 0 && s.npWall.scroll.Y > s.npWall.scroll.MaxY {
				s.npWall.scroll.Y, s.npWall.velY, s.npWall.gliding = s.npWall.scroll.MaxY, 0, false
			}
			if npAbs32(s.npWall.velY) < 8 {
				s.npWall.gliding = false
			} else {
				c.After(16 * time.Millisecond)
			}
		}
		scroll := ui.Scroll(c).Grow(1).TrackScroll(&s.npWall.scroll).Padding(4, 2, 12, 2)
		scroll.Children(func() {
			col := ui.Column(c).FillWidth().Gap(gap).
				Draggable(&s.npWall.drag, ui.DraggableOptions{Axis: ui.Vertical})
			col.Children(func() {
				for r := 0; r*cols < len(shown); r++ {
					ui.Row(c).FillWidth().Gap(gap).Children(func() {
						for cix := 0; cix < cols; cix++ {
							k := r*cols + cix
							if k >= len(shown) {
								break
							}
							orig := shown[k]
							song := items[orig]
							cardCol := ui.Column(c).Width(card).Gap(6)
							cardCol.Children(func() {
								box := ui.Box(c).Width(card).Height(card).Radius(14)
								if orig == cur {
									box = box.Border(2, t.Accent)
								}
								box.Children(func() {
									s.coverElem(c, song.CoverURL, card, card, CoverCard)
								})
								ui.Text(c, song.Title).FontSize(12.5).FontWeight(600).
									TextColor(white).MaxLines(1).Wrap()
								ui.Text(c, joinArtists(song.Artists)).FontSize(11).
									TextColor(white.Alpha(0.55)).MaxLines(1)
							})
							cardCol.OnClick(func() { s.jumpQueue(orig) })
						}
					})
				}
			})
			// 拖拽：指针每帧的位移直接挪动滚动偏移；松手按速度续滑。
			if _, dy, dragging := col.Dragged(); dragging {
				s.npWall.scroll.Y -= dy
				if s.npWall.scroll.Y < 0 {
					s.npWall.scroll.Y = 0
				}
				if s.npWall.scroll.MaxY > 0 && s.npWall.scroll.Y > s.npWall.scroll.MaxY {
					s.npWall.scroll.Y = s.npWall.scroll.MaxY
				}
				c.After(16 * time.Millisecond)
			}
			if _, vy, ok := col.DragEnded(); ok {
				s.npWall.velY = -vy
				s.npWall.gliding = npAbs32(vy) > 20
				c.After(16 * time.Millisecond)
			}
		})
	})
}
