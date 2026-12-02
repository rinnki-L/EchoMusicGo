package ui

// Cloudy 的通用控件（AGPL-3.0，取自 cloud y internal/app/ui_kit.go）：
// roundButton / iconButton 的 hover+press、segment 的 30 高轨道与胶囊。
// 只放与 app 状态无关的部分；带业务语义的按钮仍由各页组装。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// motionHover 是 Cloudy 的 hover 颜色时长。
const motionHover = 150 * time.Millisecond

// roundButton 是无底色图标按钮的底：size 的图标配 size+16 的命中区，
// 圆形 hover、按下 0.88 回弹。
func roundButton(c *ui.Context, size float32, color ui.Color, label string) ui.Element {
	b := ui.ButtonBase(c).Size(size+16, size+16).Center().Radius(999).
		Label(label).TextColor(color)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	b = b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: motionHover}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	return b.AnimatePose(pose, ui.Snappy)
}

// cloudySegmented 是 Cloudy 的 30 高分段控件（无液体透镜版）：
// 轨道 30、胶囊内缩 3、两端 999；选中文字 600，其余 400/62%。
// 返回选择是否变化。
func cloudySegmented(c *ui.Context, selected *int, labels ...string) bool {
	return cloudySegmentedNamed(c, "", selected, labels...)
}

func cloudySegmentedNamed(c *ui.Context, name string, selected *int, labels ...string) bool {
	if len(labels) == 0 || selected == nil {
		return false
	}
	t := c.Theme()
	const height, inset = float32(30), float32(3)
	width := float32(0)
	for _, label := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: label, Size: 13})
		width = max(width, w+30)
	}
	track, capsule, press := segColors(t.Dark)
	// SegmentedBase 会把越界下标拉回 0；先把 -1 规范成 0，避免第一帧
	// 被误判成「用户改选」而触发一次重新加载。
	if *selected < 0 {
		*selected = 0
	}
	if *selected >= len(labels) {
		*selected = len(labels) - 1
	}
	before := *selected
	parts := ui.SegmentedBase(c, selected, len(labels))
	if name != "" {
		parts.Track.Label(name)
	}
	sel := *selected
	parts.Track.Height(height).Padding(inset).Radius(999).Background(track).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{
				X: r.X + inset + float32(sel)*width,
				Y: r.Y + inset,
				W: width,
				H: r.H - 2*inset,
			}, capsule, 999)
		}).Children(func() {
		for i, label := range labels {
			seg := parts.Segment(i).Width(width).Height(height - 2*inset).
				Center().Radius(999).Label(label)
			on := i == *selected
			bg := ui.Transparent
			if seg.Pressed() && !on {
				bg = press
			}
			seg = seg.Background(seg.AnimateColor("bg", bg, ui.Animation{Duration: motionHover}))
			color, weight := t.Text.Alpha(0.62), 400
			if on {
				color, weight = t.Text, 600
			} else if seg.Hovered() {
				color = t.Text
			}
			seg.Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(weight).
					TextColor(color).SingleLine()
			})
		}
	})
	return *selected != before
}

func segColors(dark bool) (track, capsule, press ui.Color) {
	if dark {
		return ui.RGBA(255, 255, 255, 0.07), ui.RGBA(255, 255, 255, 0.17), ui.RGBA(255, 255, 255, 0.07)
	}
	return ui.RGBA(0, 0, 0, 0.055), ui.Hex("#ffffff"), ui.RGBA(0, 0, 0, 0.06)
}
