package ui

// Cloudy 每日推荐大卡（AGPL-3.0，取自 internal/app/ui_daily.go）：
// 212 高 / 24 圆角的台历式卡片，封面取色 Oklab 渐层 + 240px 日期水印 +
// 左侧播放胶囊 + 右侧三首歌 + 封面堆叠与旋转黑胶。
//
// 不做 Cloudy 的翻页 deck / 液体动效（依赖 backdrop 位图与 shader），
// 但构成它视觉主体的渐层、水印、歌单、封面与唱片都按源码尺寸实现。

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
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
