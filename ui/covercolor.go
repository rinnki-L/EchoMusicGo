package ui

// 封面主色与背景氛围色。
//
// 逐字移植上游两段实现：
//
//   - 主色采样：services/playback/PlaybackArtwork.cpp:30-57 的 18 色相桶加权投票；
//     跳过近黑/近白/低饱和像素，按「饱和 × 明度适中性」加权，取最重桶的均值。
//   - 氛围色：modules/EchoMusic/Theme/AccentPalette.cpp:137-156 里 atmosphere 一项，
//     即 Oklab 中把明度固定到 0.56（深色主题）、彩度压到 0.065 以内，保住色相。
//
// 只做纯计算，不碰网络/UI；采样在封面解码时做一次（见 cover.go），不每帧算。

import (
	"bytes"
	"image"
	"image/color"
	_ "image/gif"  // 采样器解码封面
	_ "image/jpeg" // 采样器解码封面
	_ "image/png"  // 采样器解码封面
	"math"

	"github.com/egoist/mygo/ui"
)

// maxSampleSide 是上游采样前的最大尺寸门槛（PlaybackArtwork.cpp:20-21）。
const maxSampleSide = 4096

// sampleGrid 是上游采样网格 64×64（PlaybackArtwork.cpp:37）。
const sampleGrid = 64

// hueBuckets 是上游的 18 个色相桶（PlaybackArtwork.cpp:30-32）。
const hueBuckets = 18

// dominantColor 从封面字节里取主色。ok 为 false 表示图不合法、过大，
// 或整张图没有够饱和的像素（例如纯灰封面）——此时界面回退到主题 accent。
func dominantColor(data []byte) (ui.Color, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return ui.Color{}, false
	}
	if cfg.Width > maxSampleSide || cfg.Height > maxSampleSide {
		return ui.Color{}, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ui.Color{}, false
	}
	return dominantColorOf(img)
}

// dominantColorOf 是采样本体：在 64×64 网格上按上游规则投票。
// 上游先做一次平滑缩放（Qt SmoothTransformation）；这里用等距点采样近似，
// 少一次完整缩放，投票结果对封面这种大色块构图没有可见差别。
func dominantColorOf(img image.Image) (ui.Color, bool) {
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return ui.Color{}, false
	}
	type bucket struct {
		weight  float64
		r, g, b float64
	}
	var buckets [hueBuckets]bucket
	for gy := 0; gy < sampleGrid; gy++ {
		y := b.Min.Y + (gy*2+1)*b.Dy()/(sampleGrid*2)
		for gx := 0; gx < sampleGrid; gx++ {
			x := b.Min.X + (gx*2+1)*b.Dx()/(sampleGrid*2)
			px := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if px.A < 200 {
				continue
			}
			h, sat, light := rgbToHSL(px.R, px.G, px.B)
			if light < 0.15 || light > 0.92 || sat < 0.18 {
				continue
			}
			score := float64(sat) * math.Max(0.15, 1-math.Abs(float64(light)-0.5)*1.2)
			idx := int(float64(h) * hueBuckets)
			if idx < 0 {
				idx = 0
			}
			if idx >= hueBuckets {
				idx = hueBuckets - 1
			}
			slot := &buckets[idx]
			slot.weight += score
			slot.r += float64(px.R) * score
			slot.g += float64(px.G) * score
			slot.b += float64(px.B) * score
		}
	}
	best := buckets[0]
	for _, slot := range buckets[1:] {
		if slot.weight > best.weight {
			best = slot
		}
	}
	if best.weight <= 0 {
		return ui.Color{}, false
	}
	mean := func(sum float64) uint8 {
		return uint8(math.Round(math.Max(0, math.Min(sum/best.weight, 255))))
	}
	return ui.RGB(mean(best.r), mean(best.g), mean(best.b)), true
}

// rgbToHSL 返回 h∈[0,1)、s∈[0,1]、l∈[0,1]，与 QColor::hslHueF/
// hslSaturationF/lightnessF 同一口径（HSL，不是 HSV）。
func rgbToHSL(r, g, b uint8) (h, s, l float32) {
	rf, gf, bf := float64(r)/255, float64(g)/255, float64(b)/255
	maxv := math.Max(rf, math.Max(gf, bf))
	minv := math.Min(rf, math.Min(gf, bf))
	l64 := (maxv + minv) / 2
	delta := maxv - minv
	if delta == 0 {
		return 0, 0, float32(l64)
	}
	s64 := delta / (1 - math.Abs(2*l64-1))
	var h64 float64
	switch maxv {
	case rf:
		h64 = math.Mod((gf-bf)/delta, 6)
	case gf:
		h64 = (bf-rf)/delta + 2
	default:
		h64 = (rf-gf)/delta + 4
	}
	h64 *= 60
	if h64 < 0 {
		h64 += 360
	}
	return float32(h64 / 360), float32(s64), float32(l64)
}

// atmosphereColorOf 把封面主色变成背景氛围色：Oklab 里明度 0.56、彩度压到
// 0.065 以内（AccentPalette.cpp:141,156），所以任何封面都得到同档亮度的淡色，
// 不会出现一张亮封面把背景洗白。
func atmosphereColorOf(dominant ui.Color) ui.Color {
	lab := oklabFromRGB(dominant.R, dominant.G, dominant.B)
	chroma := math.Hypot(lab.a, lab.b)
	scale := 0.0
	if chroma > 0 {
		scale = math.Min(0.55, 0.065/chroma)
	}
	r, g, b := oklabToRGB(0.56, lab.a*scale, lab.b*scale)
	return ui.RGB(r, g, b)
}

// ---------------- Oklab（AccentPalette.cpp:15-69 的直译） ----------------

type oklab struct{ l, a, b float64 }

func srgbLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func srgbGamma(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1.0/2.4) - 0.055
}

func oklabFromRGB(r, g, b uint8) oklab {
	rl := srgbLinear(float64(r) / 255)
	gl := srgbLinear(float64(g) / 255)
	bl := srgbLinear(float64(b) / 255)
	l := math.Cbrt(0.4122214708*rl + 0.5363325363*gl + 0.0514459929*bl)
	m := math.Cbrt(0.2119034982*rl + 0.6806995451*gl + 0.1073969566*bl)
	s := math.Cbrt(0.0883024619*rl + 0.2817188376*gl + 0.6299787005*bl)
	return oklab{
		l: 0.2104542553*l + 0.793617785*m - 0.0040720468*s,
		a: 1.9779984951*l - 2.428592205*m + 0.4505937099*s,
		b: 0.0259040371*l + 0.7827717662*m - 0.808675766*s,
	}
}

func oklabChannels(lab oklab) [3]float64 {
	x := math.Pow(lab.l+0.3963377774*lab.a+0.2158037573*lab.b, 3)
	y := math.Pow(lab.l-0.1055613458*lab.a-0.0638541728*lab.b, 3)
	z := math.Pow(lab.l-0.0894841775*lab.a-1.291485548*lab.b, 3)
	return [3]float64{
		4.0767416621*x - 3.3077115913*y + 0.2309699292*z,
		-1.2684380046*x + 2.6097574011*y - 0.3413193965*z,
		-0.0041960863*x - 0.7034186147*y + 1.707614701*z,
	}
}

func oklabInGamut(rgb [3]float64) bool {
	const eps = 1e-7
	for _, c := range rgb {
		if c < -eps || c > 1+eps {
			return false
		}
	}
	return true
}

// oklabToRGB 先限明度，再在色相/明度不变的前提下用二分把彩度收进 sRGB 色域
// （AccentPalette.cpp:50-69），避免直接钳位带来的色相漂移。
func oklabToRGB(l, a, b float64) (uint8, uint8, uint8) {
	lab := oklab{l: math.Max(0, math.Min(l, 1)), a: a, b: b}
	rgb := oklabChannels(lab)
	if !oklabInGamut(rgb) {
		low, high := 0.0, 1.0
		for i := 0; i < 22; i++ {
			scale := (low + high) / 2
			if oklabInGamut(oklabChannels(oklab{lab.l, lab.a * scale, lab.b * scale})) {
				low = scale
			} else {
				high = scale
			}
		}
		rgb = oklabChannels(oklab{lab.l, lab.a * low, lab.b * low})
	}
	channel := func(v float64) uint8 {
		return uint8(math.Round(math.Max(0, math.Min(srgbGamma(v), 1)) * 255))
	}
	return channel(rgb[0]), channel(rgb[1]), channel(rgb[2])
}
