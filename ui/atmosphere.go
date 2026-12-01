package ui

// 背景氛围：把当前播放封面的主色淡染到窗口顶部，给整窗一个跟着封面走的
// 色调（上游 modules/EchoMusic/Theme/ThemeBackground.qml:78-133 的 atmosphere
// 层）。
//
// 实现差异（随本阶段报告）：
//   - 上游是 ShaderEffect（ThemeBackground.qml:92-104）+ 软件回退的五档渐变
//     （:108-133）。MyGo 没有 shader，这里直接画同一套五档渐变（LinearGradient），
//     峰值/中段不透明度沿用上游深色值 0.30 / 0.123，按可读性略微压到 0.24 / 0.10。
//   - 上游 atmosphere 是整个窗口背景上的一层；本应用的面板（内容区 #29292b、
//     侧栏 #171718）是不透明面板，只有 6px 缝隙露出窗口底，画在窗口背景上几乎
//     看不见。所以这里把同一渐变画进两块面板的底色（面板填充 = 主色 → 透明），
//     位置仍是「从顶部往下淡出」，视觉上等价于顶部氛围。
//   - 没有 dithering（上游为避免色带做的 1 码值扰动）；深色渐变在 8 位色下
//     可能有轻微色带，这是与上游的已知差异。
//
// 渐变每帧直接作为 LinearGradient 绘制（GPU 端 5 个色标），不需要先烘成
// Bitmap：烘 Bitmap 需要在 Painter 回调里画 Canvas，多一次纹理上传，收益为负。
// 封面主色只在封面解码时算一次（cover.go），这里每帧只做颜色混合。

import "github.com/egoist/mygo/ui"

const (
	// 上游 ThemeBackground.qml:81-82 的深色峰值/中段。
	atmospherePeak = 0.24
	atmosphereMid  = 0.10
)

// atmosphereStops 是上游软件回退的五档位置（ThemeBackground.qml:112-131）。
var atmosphereStops = [5]float32{0, 0.22, 0.55, 0.802, 1}

// atmosphereGradient 返回盖在底色上的氛围渐变：顶部 peak，0.22 处略降，
// 0.55 到中段，0.802 只剩三成，底部透明。色标以 alpha 叠加，调用方给的
// 底色决定最终观感。
func atmosphereGradient(tint ui.Color) ui.LinearGradient {
	alphas := [5]float32{
		atmospherePeak,
		atmospherePeak * 0.94,
		atmosphereMid,
		atmosphereMid * 0.3,
		0,
	}
	stops := make([]ui.GradientStop, 0, len(atmosphereStops))
	for i, at := range atmosphereStops {
		stops = append(stops, ui.GradientStop{Color: tint.Alpha(alphas[i]), At: at})
	}
	// 角度 180 = 从上往下（element.go:830-831）。
	return ui.LinearGradient{Angle: 180, Stops: stops}
}

// atmospherePanelFill 把氛围渐变与面板底色合成不透明色标。
// 面板填充本身只能是纯色或渐变，不能叠两层，所以这里先 Over 再交给 painter。
func atmospherePanelFill(tint, base ui.Color) ui.LinearGradient {
	g := atmosphereGradient(tint)
	for i := range g.Stops {
		g.Stops[i].Color = g.Stops[i].Color.Over(base)
	}
	return g
}

// coverAtmosphere 返回当前播放封面的氛围色。
// 没有正在播放的封面、或封面是灰/纯色（取不到主色）时返回 false，
// 面板保持原来的纯色底，不假装有一层氛围。
func (s *Shell) coverAtmosphere() (ui.Color, bool) {
	if s == nil || !s.hasPlaying {
		return ui.Color{}, false
	}
	dominant, ok := s.covers.accent(s.nowPlaying.CoverURL)
	if !ok {
		return ui.Color{}, false
	}
	return atmosphereColorOf(dominant), true
}
