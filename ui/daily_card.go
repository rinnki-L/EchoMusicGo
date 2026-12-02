package ui

// Cloudy 每日推荐大卡（AGPL-3.0，取自 internal/app/ui_daily.go）：
// 212 高 / 24 圆角的台历式卡片，封面取色 Oklab 渐层 + 240px 日期水印 +
// 左侧播放胶囊 + 右侧三首歌 + 封面堆叠与旋转黑胶。
//
// 不做 Cloudy 的翻页 deck / 液体动效（依赖 backdrop 位图与 shader），
// 但构成它视觉主体的渐层、水印、歌单、封面与唱片都按源码尺寸实现。

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	dailyCardHeight = 212
	dailyCardRadius = 24
	dailyPadX       = 32
	dailySleeveSize = 156
	dailyRecordSize = 146
)

// dailyArt 是「每日推荐」页头部那张 212×212 的当日封面（Cloudy
// ui_daily.go:17-40 dailyArt）：首曲封面铺满、底部压暗、左下角大号日期
// 与「几月 · 星期」。没有封面时用中性灰底，日期照常显示。
func (s *Shell) dailyArt(c *ui.Context, now time.Time, size float32) {
	white := ui.Hex("#ffffff")
	radius := size * 0.07
	box := ui.Box(c).Size(size, size).Shrink(0).Radius(radius).
		Background(ui.Hex("#3a3a40")).Shadow(0, 18, 40, -10, s.pal.cardShade)
	var coverURL string
	if len(s.daily) > 0 {
		coverURL = s.daily[0].Song.CoverURL
	}
	box.Children(func() {
		if coverURL != "" {
			if bm := s.covers.get(coverURL); bm != nil {
				ui.Image(c, bm).Absolute().Left(0).Top(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius)
			} else {
				s.covers.request(coverURL)
			}
		}
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0), At: 0.35},
				{Color: ui.RGBA(0, 0, 0, 0.4), At: 1},
			}})
		ui.Column(c).Absolute().Left(size * 0.09).Bottom(size * 0.08).TextColor(white).Children(func() {
			ui.Textf(c, "%d", now.Day()).FontSize(size * 0.44).FontWeight(300).
				LetterSpacing(-size * 0.02).FontFeatures("tnum").LineHeight(1)
			ui.Textf(c, "%d月 · %s", int(now.Month()), weekdayCN(now)).
				FontSize(max(11, size*0.075)).FontWeight(600).TextColor(white.Alpha(0.85))
		})
	})
}

func hsv(r, g, b float64) (h, s, v float64) {
	max, min := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v = max
	d := max - min
	if d == 0 {
		return 0, 0, v
	}
	s = d / max
	switch {
	case max == r:
		h = math.Mod((g-b)/d, 6)
	case max == g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func hsvColor(h, s, v float64) ui.Color {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	to8 := func(f float64) uint8 {
		n := int((f + m) * 255)
		if n < 0 {
			n = 0
		}
		if n > 255 {
			n = 255
		}
		return uint8(n)
	}
	return ui.RGB(to8(r), to8(g), to8(b))
}

// dailyColors 按封面主色推出 Cloudy 的三层色（ui_daily.go:230-238）。
func dailyColors(cover ui.Color) (deep, rich, glow ui.Color) {
	h, s, _ := hsv(float64(cover.R)/255, float64(cover.G)/255, float64(cover.B)/255)
	if cover.A == 0 || s < 0.08 {
		h, s = 356, 0.74 // Cloudy 缺省网易红
	}
	s = math.Min(0.92, math.Max(0.45, s))
	return hsvColor(h, s, 0.24), hsvColor(h+16, s*0.9, 0.5), hsvColor(h+32, s*0.55, 1)
}

// paintDailyBackdrop 画 Cloudy 的 Oklab 渐层 + 封面染色 + 左侧压暗
// （ui_daily.go:246-288）。直接画在卡片的 Draw 里，保证内容在其上。
func paintDailyBackdrop(pn *ui.Painter, box ui.Rect, bm *ui.Bitmap, deep, rich, glow ui.Color) {
	pn.FillGradient(box, ui.LinearGradient{
		Angle: 100, Oklab: true,
		Stops: []ui.GradientStop{
			{Color: deep, At: 0.1},
			{Color: rich, At: 0.85},
			{Color: rich.Mix(deep, 0.3), At: 1},
		},
	}, dailyCardRadius)
	if bm != nil {
		pn.ImageRegion(bm, ui.Rect{}, box, ui.ImageOptions{Tint: ui.Hex("#ffffff").Alpha(0.28)})
	}
	pn.FillGradient(box, ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0},
			{Color: deep.Alpha(0), At: 0.6},
		},
	}, dailyCardRadius)
	glowRect := ui.Rect{X: box.X + box.W*0.62, Y: box.Y + box.H*0.1, W: 240, H: 200}
	pn.FillGradient(glowRect, ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: glow.Alpha(0.32), At: 0},
			{Color: glow.Alpha(0), At: 1},
		},
	}, 999)
	pn.Stroke(ui.Rect{X: box.X + 0.5, Y: box.Y + 0.5, W: box.W - 1, H: box.H - 1},
		ui.Hex("#ffffff").Alpha(0.10), dailyCardRadius, 1)
}

// dailyPlayPill 是 Cloudy 的白色播放胶囊（ui_daily.go:350-403）。
func dailyPlayPill(c *ui.Context, playing bool, play func()) {
	white := ui.Hex("#ffffff")
	b := ui.ButtonBase(c).Height(38).PaddingX(20).Gap(8).Radius(999).
		AlignItems(ui.Center).Label("播放").TextColor(ui.Hex("#1d1d1f"))
	fill := white
	if b.Hovered() {
		fill = ui.Hex("#f2f2f4")
	}
	b = b.Background(fill)
	if motionEnabled {
		pose := ui.Pose{}
		if b.Pressed() {
			pose.Scale = 0.95
		}
		b = b.AnimatePose(pose, ui.Snappy)
	}
	b.Children(func() {
		ui.Icon(c, iconPlay).Size(14, 14).TextColor(ui.Hex("#1d1d1f"))
		if playing {
			for i := 0; i < 4; i++ {
				ui.Box(c).Width(2).Height(10 + float32(i%2)*4).Radius(1).
					Background(c.Theme().Accent)
			}
		} else {
			ui.Text(c, "播放").FontSize(14).FontWeight(650).TextColor(ui.Hex("#1d1d1f"))
		}
	})
	if b.Clicked() && play != nil {
		play()
	}
}

// dailyRecord 是卡片右侧的黑胶 + 封套（ui_daily.go:444-522）。
func dailyRecord(c *ui.Context, cover *ui.Bitmap, accent ui.Color, _ bool) ui.Element {
	white := ui.Hex("#ffffff")
	row := ui.Row(c).Width(240).Height(190).AlignItems(ui.Center)
	row.Children(func() {
		sleeve := ui.Box(c).Size(dailySleeveSize, dailySleeveSize).Radius(14).
			Border(1, white.Alpha(0.14)).Shadow(0, 10, 26, -8, ui.RGBA(0, 0, 0, 0.5))
		if cover != nil {
			sleeve.Children(func() {
				ui.Image(c, cover).Absolute().Left(0).Top(0).Right(0).Bottom(0).
					Fit(ui.Cover).Radius(14)
			})
		} else {
			sleeve.Background(accent.Mix(ui.Hex("#000000"), 0.35))
		}
		disc := ui.Box(c).Size(dailyRecordSize, dailyRecordSize).Radius(999).
			Background(ui.Hex("#0e0e10")).Border(1, white.Alpha(0.16)).MarginLeft(-28)
		disc.Draw(func(p *ui.Painter, r ui.Rect) {
			for d := float32(4); d < r.W/2-3; d += 2.2 {
				p.Stroke(ui.Rect{X: r.X + d, Y: r.Y + d, W: r.W - 2*d, H: r.H - 2*d},
					white.Alpha(0.05), r.W/2-d, 1)
			}
		})
		disc.Children(func() {
			ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(999).
				LinearGradient(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
					{Color: white.Alpha(0.16), At: 0},
					{Color: white.Alpha(0), At: 0.45},
				}})
			ui.Box(c).Absolute().Left(51).Top(51).Size(44, 44).Radius(999).
				Background(ui.Hex("#d8262d"))
			ui.Box(c).Absolute().Left(70).Top(70).Size(6, 6).Radius(999).
				Background(ui.Hex("#0b0b0d"))
		})
	})
	return row
}

// dailySongList 是 Cloudy 卡内的三首歌（ui_daily.go:405-440）。
func dailySongList(c *ui.Context, rows []SearchRow, play func(int)) ui.Element {
	if len(rows) == 0 {
		return ui.Box(c).Size(0, 0)
	}
	white := ui.Hex("#ffffff")
	list := ui.Column(c).Width(236).Gap(2).Children(func() {
		for i, row := range rows {
			if i >= 3 {
				break
			}
			idx := i
			r := ui.ButtonBase(c).FillWidth().Height(30).Padding(0, 12).Gap(10).
				Radius(14).AlignItems(ui.Center).Label(row.Title)
			if r.Hovered() {
				r = r.Background(white.Alpha(0.1))
			}
			r.Children(func() {
				ui.Box(c).Size(24, 24).Radius(999).Center().
					Background(white.Alpha(0.14)).Children(func() {
					ui.Text(c, fmt.Sprintf("%02d", idx+1)).FontSize(11).TextColor(white.Alpha(0.85))
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, row.Title).FontSize(13).FontWeight(600).
						TextColor(white).MaxLines(1)
					ui.Text(c, row.Artists).FontSize(11.5).
						TextColor(white.Alpha(0.6)).MaxLines(1)
				})
			})
			if r.Clicked() && play != nil {
				play(idx)
			}
		}
	})
	return list
}
