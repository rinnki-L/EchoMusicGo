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

// motionLevel：0=full（全部动效）、1=lite（只保留颜色淡入）、2=off（无动效）。
// 每帧由 Shell.applyTheme 同步；系统「减少动态效果」等同于 off。
// Cloudy docs/ui.md 的三档纪律在此收口到一处，避免每个控件各判一次。
var (
	motionLevel   int
	motionEnabled = true
)

const (
	motionFull = iota
	motionLite
	motionOff
)

// motionAnim 在 off/lite 下把动画压成瞬变；颜色由 MyGo 自己的 ReduceMotion 处理。
func motionAnim(d time.Duration) ui.Animation {
	if !motionEnabled {
		return ui.Animation{}
	}
	return ui.Animation{Duration: d}
}

// roundButton 是无底色图标按钮的底：size 的图标配 size+16 的命中区，
// 圆形 hover、按下 0.88 回弹。
func roundButton(c *ui.Context, size float32, color ui.Color, label string) ui.Element {
	b := ui.ButtonBase(c).Size(size+16, size+16).Center().Radius(999).
		Label(label).TextColor(color)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	b = b.Background(b.AnimateColor("bg", bg, motionAnim(motionHover)))
	if !motionEnabled {
		return b
	}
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

// segSpring 是选中胶囊滑行的弹簧：340ms、回弹 0.06。
var segSpring = ui.Animation{Spring: ui.SpringOptions{
	Duration: 340 * time.Millisecond, Bounce: 0.06,
}}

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
	// 胶囊目标位；选中变化时用弹簧滑过去，滑动期间略微抬高，落定压平。
	targetX := inset + float32(sel)*width
	capX, capW, lift := targetX, width, float32(0)
	if motionEnabled {
		capX = parts.Track.AnimateTo("seg-x", targetX, segSpring)
		capW = parts.Track.AnimateTo("seg-w", width, segSpring)
		moving := npAbs32(capX-targetX) > 0.5 || npAbs32(capW-width) > 0.5
		to := float32(0)
		if moving {
			to = 1
		}
		lift = parts.Track.AnimateTo("seg-lift", to,
			ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut})
	}
	capFill := capsule
	if lift > 0 {
		capFill = capsule.Mix(ui.Hex("#ffffff"), 0.20*lift)
	}
	parts.Track.Height(height).Padding(inset).Radius(999).Background(track).
		AlignSelf(ui.Center).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if capW <= 0 {
				return
			}
			x := r.X + capX
			y := r.Y + inset - 2*lift
			h := r.H - 2*inset + 2*lift
			rect := ui.Rect{X: x, Y: y, W: capW, H: h}
			if lift > 0 {
				p.Shadow(rect, 999, 0, 2+3*lift, 8*lift, -1,
					ui.RGBA(0, 0, 0, 0.18*lift))
			}
			p.Fill(rect, capFill, 999)
			if lift > 0 {
				p.Fill(ui.Rect{X: x + 1, Y: y + 1, W: max(0, capW-2), H: h * 0.45},
					ui.RGBA(255, 255, 255, 0.14*lift), 999)
			}
		}).Children(func() {
		for i, label := range labels {
			seg := parts.Segment(i).Width(width).Height(height - 2*inset).
				Center().Radius(999).Label(label)
			on := i == *selected
			bg := ui.Transparent
			if seg.Pressed() && !on {
				bg = press
			}
			seg = seg.Background(seg.AnimateColor("bg", bg, motionAnim(motionHover)))
			color, weight := t.Text.Alpha(0.62), 400
			if on {
				color, weight = t.Text, 600
			} else if seg.Hovered() {
				color = t.Text
			}
			if motionEnabled {
				color = seg.AnimateColor("fg", color, motionAnim(motionHover))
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

// pillBase is Cloudy's capsule button: 36 high, 18 across, 999 round,
// hover 150ms and a 0.96 press.
func pillBase(c *ui.Context, bg, fg ui.Color) ui.Element {
	b := ui.ButtonBase(c).Height(36).PaddingX(18).Gap(8).Radius(999).
		AlignItems(ui.Center).TextColor(fg)
	fill := bg
	if b.Hovered() {
		fill = bg.Mix(ui.RGBA(255, 255, 255, 1), 0.12)
	}
	b = b.Background(b.AnimateColor("bg", fill, motionAnim(motionHover)))
	if !motionEnabled {
		return b
	}
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	return b.AnimatePose(pose, ui.Snappy)
}

// pillButton is a capsule with an icon and words.
func pillButton(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color) ui.Element {
	b := pillBase(c, bg, fg)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14)
		}
		ui.Text(c, label).FontSize(14).FontWeight(600).SingleLine()
	})
	return b
}

// primaryButton is Cloudy's accent capsule, replacing primaryButton.
func primaryButton(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	return pillButton(c, nil, label, t.Accent, t.AccentText)
}

// dangerButton 是 Cloudy 的红色胶囊：删除等破坏性动作的确认（docs/ui.md）。
func dangerButton(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	return pillButton(c, nil, label, t.Danger.Alpha(0.14), t.Danger)
}

// playPause draws the icon of b, a button that plays and pauses: the icon
// going shrinks and fades as the one coming grows in, with a little spring.
func playPause(c *ui.Context, b ui.Element, playing bool, size float32) {
	to := float32(0)
	if playing {
		to = 1
	}
	v := b.Jump("playing", to)
	if motionEnabled {
		v = b.AnimateTo("playing", to, ui.Animation{Spring: ui.SpringOptions{
			Duration: 340 * time.Millisecond, Bounce: 0.3,
		}})
	}
	ui.Box(c).Size(size, size).Children(func() {
		for _, icon := range []struct {
			svg   *ui.SVG
			shown float32
		}{{iconPlay, 1 - v}, {iconPause, v}} {
			if icon.shown <= 0.01 {
				continue
			}
			s := 0.4 + 0.6*icon.shown
			ui.Icon(c, icon.svg).Absolute().Top(0).Left(0).Size(size, size).
				Scale(s, s).Opacity(min(icon.shown, 1))
		}
	})
}

// accentPlayButton is a round accent play/pause button, as the player bar's.
func accentPlayButton(c *ui.Context, playing bool, buttonSize float32, lang string) ui.Element {
	t := c.Theme()
	label := "播放"
	if playing {
		label = "暂停"
	}
	if normalizeLanguage(lang) == langEnglish {
		if playing {
			label = "Pause"
		} else {
			label = "Play"
		}
	}
	b := ui.ButtonBase(c).Width(buttonSize).Height(buttonSize).Center().Radius(999).
		Padding(0).Background(t.Accent).Label(label)
	if b.Hovered() {
		b = b.Background(t.AccentHover)
	}
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.90
	}
	if motionEnabled {
		b = b.AnimatePose(pose, ui.Snappy)
	}
	b.Children(func() { playPause(c, b, playing, buttonSize*0.45) })
	return b
}
