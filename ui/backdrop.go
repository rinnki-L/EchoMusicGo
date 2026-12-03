package ui

// 八景背景：移植自 Cloudy 1.4.2 internal/app/backdrop*.go（AGPL-3.0）。
//
// 八景（烟雾/丝绸/光斑/极光/星空/深海/波纹/月夜）各是一段 Kage 片元着色器，
// 用 MyGo v0.11.1 的 ui/shader 编译并绘制。Cloudy 本体把每景写成它自建 DSL
// 交给同一套 shader；这里逐段搬来，只把入口与 uniform 装配改成我们自己的
// `drawBackdropScene`。烟雾在原版是画布绘制，这里也写成 shader 以便「八景
// 逐一编译」并可统一在 GPU 上绘制。
//
// 着色器只用 Kage 支持的内建函数（sin/cos/exp/pow/fract/floor/mix/smoothstep/
// step/length/normalize/dot/atan2/abs/clamp/min/max、dfdx/dfdy）与自定函数；
// 不依赖 Cloudy fork 的任何额外语法。

// sceneHead 是各景共用的 uniform 头。
const sceneHead = `package main

var Time float
var Bass float
var Deep vec4
var A vec4
var B vec4
var C vec4
`

// sceneNoise 是各景共用的噪声与加色。
const sceneNoise = `
func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func hash1(n float) float {
	return hash(vec2(n*1.37, 17.0-n*0.61))
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * (3.0 - 2.0*f)
	a := hash(i)
	b := hash(i + vec2(1, 0))
	c := hash(i + vec2(0, 1))
	d := hash(i + vec2(1, 1))
	return mix(mix(a, b, u.x), mix(c, d, u.x), u.y)
}

func fbm(p vec2) float {
	v := 0.0
	amp := 0.5
	for i := 0; i < 5; i++ {
		v += amp * noise(p)
		p = p*2.03 + vec2(1.7, 9.2)
		amp *= 0.5
	}
	return v
}

func screen(c vec3, light vec3) vec3 {
	return 1.0 - (1.0-c)*(1.0-min(light, vec3(1)))
}

func grain(pos vec2) float {
	return (hash(pos*1.31+vec2(0.7, 3.3)) - 0.5) * 0.008
}
`

// fogSource 是烟雾。
