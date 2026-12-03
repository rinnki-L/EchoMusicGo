package ui

import (
	"math"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// npSceneIDs / npSceneLabels 是八景的 id 与中文名（顺序与 Cloudy 一致）。
var npSceneIDs = []string{"fog", "silk", "bokeh", "aurora", "stars", "deep", "ripple", "moon"}
var npSceneLabels = []string{"烟雾", "丝绸", "光斑", "极光", "星空", "深海", "波纹", "月夜"}

// npSceneSources 是各景主着色器源码。
var npSceneSources = []string{
	fogSource, silkSource, bokehSource, auroraSource,
	starsSource, deepSource, poolSource, moonSource,
}

// npSceneShaders 各景主着色器（sync.Once 编译）；用函数取，便于测试逐景编译。
func npSceneShader(i int) *shader.Shader { return npSceneShaderCache[i]() }

var npSceneShaderCache = []func() *shader.Shader{
	sync.OnceValue(func() *shader.Shader { return shader.MustCompile(fogSource) }),
	sync.OnceValue(func() *shader.Shader { return shader.MustCompile(silkSource) }),
	sync.OnceValue(func() *shader.Shader { return shader.MustCompile(bokehSource) }),
	sync.OnceValue(func() *shader.Shader { return shader.MustCompile(auroraSource) }),
	sync.OnceValue(func() *shader.Shader { return shader.MustCompile(starsSource) }),
	sync.OnceValue(func() *shader.Shader { return shader.MustCompile(deepSource) }),
	sync.OnceValue(func() *shader.Shader { return shader.MustCompile(poolSource) }),
	sync.OnceValue(func() *shader.Shader { return shader.MustCompile(moonSource) }),
}

var starsOverShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(starsOverSource) })
var poolOverShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(poolOverSource) })

// turnHue 把色相 h 转 d 度。
func turnHue(h, d float64) float64 {
	h += d
	for h < 0 {
		h += 360
	}
	for h >= 360 {
		h -= 360
	}
	return h
}

// sceneColors 为以 tint 为封面色的一景算 deep/a/b/c（Cloudy backdrop_scenes.go）。
func sceneColors(idx int, tint ui.Color) (deep, a, b, c ui.Color) {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if idx == 6 { // 波纹：own
		return ripplesColors(h, s)
	}
	if s > 0.12 {
		s = min(max(s*1.3, 0.6), 0.85)
	}
	switch idx {
	case 2: // 光斑
		deep, a, b, c = hsvColor(h, s, 0.19), hsvColor(h, s*0.85, 0.95), hsvColor(turnHue(h, 14), s*0.6, 0.95), hsvColor(turnHue(h, -10), s*0.25, 1)
	case 3: // 极光
		deep, a, b, c = hsvColor(h, s*0.9, 0.12), hsvColor(h, s, 0.95), hsvColor(turnHue(h, 28), s*0.6, 0.85), hsvColor(h, s*0.25, 1)
	case 4: // 星空
		deep, a, b, c = hsvColor(h, s*0.85, 0.09), hsvColor(h, s*0.75, 0.46), hsvColor(h, s*0.45, 0.8), hsvColor(h, s*0.4, 1)
	case 5: // 深海
		deep, a, b, c = hsvColor(h, s, 0.16), hsvColor(h, s, 0.75), hsvColor(turnHue(h, -12), s*0.55, 0.95), hsvColor(h, s*0.22, 1)
	case 7: // 月夜
		deep, a, b, c = hsvColor(h, s*0.9, 0.11), hsvColor(h, s, 0.8), hsvColor(turnHue(h, 18), s*0.6, 0.9), hsvColor(h, s*0.2, 1)
	}
	if s <= 0.12 {
		dark := ui.RGB(0, 0, 0)
		a, b, c = a.Mix(dark, 0.4), b.Mix(dark, 0.4), c.Mix(dark, 0.3)
	}
	return deep, a, b, c
}

// ripplesColors 是波纹的水色（Cloudy backdrop_pool.go poolColors）。
func ripplesColors(h, s float64) (deep, a, b, c ui.Color) {
	sat := 0.8 - 0.36*max(0, math.Cos(h*math.Pi/180))
	if s <= 0.12 {
		sat = 0
	}
	h = turnHue(h, 38*math.Exp(-(h-55)*(h-55)/(28*28)))
	tone := func(turn, k, lum float64) ui.Color {
		col := hsvColor(turnHue(h, turn), sat*k, 1)
		rr, gg, bb := float64(col.R)/255, float64(col.G)/255, float64(col.B)/255
		scale := lum / (0.2126*rr + 0.7152*gg + 0.0722*bb)
		ch := func(v float64) uint8 { return uint8(min(1, v*scale)*255 + 0.5) }
		return ui.RGB(ch(rr), ch(gg), ch(bb))
	}
	return tone(0, 1, 0.41), tone(-3, 0.92, 0.49), tone(-6, 0.8, 0.58), hsvColor(h, 0.06, 1)
}

// silkColors 是丝绸的底色与四色（Cloudy backdrop_silk.go silkColors）。
func silkColors(tint ui.Color) (deep ui.Color, cs [4]ui.Color) {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s > 0.12 {
		s = min(max(s*1.15, 0.3), 0.8)
	} else {
		s = 0
	}
	ground := hsvColor(h, min(s, 0.75), 1)
	tone := func(c ui.Color, lum float64) ui.Color {
		r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
		k := lum / max(0.2126*r+0.7152*g+0.0722*b, 1e-3)
		ch := func(v float64) uint8 { return uint8(min(1, v*k)*255 + 0.5) }
		return ui.RGB(ch(r), ch(g), ch(b))
	}
	deep = tone(ground, 0.12)
	cs[0] = tone(hsvColor(turnHue(h, 28), s, 1), 0.26)
	cs[1] = tone(hsvColor(turnHue(h, -32), s, 1), 0.35)
	cs[2] = tone(hsvColor(turnHue(h, 16), s, 1), 0.45)
	cs[3] = tone(hsvColor(h, s, 1).Mix(ui.RGB(255, 255, 255), 0.35), 0.74)
	return deep, cs
}

// fogColors 是烟雾的深底与雾色。
func fogColors(tint ui.Color) (deep, fog ui.Color) {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s > 0.12 {
		s = min(max(s*1.3, 0.6), 0.85)
	}
	return hsvColor(h, s, 0.3), hsvColor(h, s*0.6, 0.72)
}

// npSceneDrops 是演示用的一圈水滴（无音乐时也让水景有涟漪）。
func npSceneDrops() []float32 {
	spots := [...][2]float32{{0.3, 0.26}, {0.74, 0.11}, {0.52, 0.78}, {0.16, 0.87}, {0.86, 0.57}, {0.45, 0.04}}
	out := make([]float32, 4*8)
	for i, s := range spots {
		out[4*i], out[4*i+1], out[4*i+2], out[4*i+3] = s[0], s[1], -1-float32(i), 1-0.08*float32(i)
	}
	return out
}

// npDemoLeaves 是演示用的落叶。
func npDemoLeaves() []float32 {
	spots := [...][4]float32{{0.2, 0.26, 0.6, 0.048}, {0.83, 0.6, 2.9, 0.057}, {0.46, 0.86, 5.2, 0.066}, {0.66, 0.18, 4.1, 0.05}}
	out := make([]float32, 4*6)
	for i, s := range spots {
		copy(out[4*i:], s[:])
	}
	return out
}

// drawBackdropScene 在 r 内画第 idx 景，以 tint 为封面色、drift 秒、bass 0–1。
func drawBackdropScene(p *ui.Painter, r ui.Rect, idx int, tint ui.Color, drift, bass, opacity float32) {
	if idx < 0 || idx >= len(npSceneIDs) {
		idx = 0
	}
	if idx == 0 { // 烟雾
		deep, fog := fogColors(tint)
		npSceneShader(0).Draw(p, r, shader.Options{Uniforms: map[string]any{
			"Time": drift, "Bass": min(bass, 1), "Deep": deep, "Fog": fog,
		}})
		return
	}
	if idx == 1 { // 丝绸
		deep, cs := silkColors(tint)
		npSceneShader(1).Draw(p, r, shader.Options{Uniforms: map[string]any{
			"Time": drift, "Bass": min(bass, 1), "High": 0.3,
			"Deep": deep, "C1": cs[0], "C2": cs[1], "C3": cs[2], "C4": cs[3],
			"Pointer": [4]float32{}, "Pull": [2]float32{},
		}})
		return
	}
	deep, a, b, c := sceneColors(idx, tint)
	u := map[string]any{"Time": drift, "Bass": min(bass, 1), "Deep": deep, "A": a, "B": b, "C": c}
	if idx == 6 { // 波纹
		u["Drops"] = npSceneDrops()
		u["Leaves"] = npDemoLeaves()
	}
	if idx == 7 { // 月夜
		u["Drops"] = npSceneDrops()
	}
	npSceneShader(idx).Draw(p, r, shader.Options{Uniforms: u})
	// 叠加：星点 / 波纹水网。
	over := -1
	switch idx {
	case 3, 4, 7: // 极光 / 星空 / 月夜
		over = 0
	case 6: // 波纹
		over = 1
	}
	if over == 0 {
		stars, horizon, shoot := float32(0), float32(1.3), float32(0)
		moon := [4]float32{}
		switch idx {
		case 3:
			stars, horizon = 0.75, 0.8
		case 4:
			stars, horizon, shoot = 1, 1.3, 1
		case 7:
			stars, horizon, moon = 1, 0.27, [4]float32{0.6, 0.215, 0.028}
		}
		starsOverShader().Draw(p, r, shader.Options{Uniforms: map[string]any{
			"Time": drift, "Bass": min(bass, 1), "C": c, "Opacity": opacity,
			"Dense": stars, "Horizon": horizon, "Shoot": shoot, "Moon": moon[:],
		}})
		return
	}
	if over == 1 {
		poolOverShader().Draw(p, r, shader.Options{Uniforms: map[string]any{
			"Time": drift, "Bass": min(bass, 1), "C": c, "Opacity": opacity,
			"Drops": npSceneDrops(), "Leaves": npDemoLeaves(),
		}})
	}
}
