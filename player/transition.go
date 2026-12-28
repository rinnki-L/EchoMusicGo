package player

// 淡变（crossfade / fade-in·out）增益曲线与设置。
//
// 语义移植自上游 echo-audio/src/transition/{mixer,decide,plan}.rs 的
// 「用一条增益曲线把音量从 0 抬到 1（淡入）或从 1 压到 0（淡出）」部分：
// 等功率曲线（equal-power，sin(πt/2)，淡入淡出叠加时总能量恒定）与线性
// 曲线。启用双轨交叠时，Preload 预解码下一首、StartCrossfade 让新旧两轨
// 同时播放并按曲线交叉淡变（见 player.go）；没有预解析源、随机模式或
// 当前曲不可交叠时保留原有「单解码 + 边界淡变」作为退化路径。
//
// 纯函数（fadeGain/fadeOutGain/normalized）不含并发与状态，便于表驱动测试。

import (
	"math"
	"time"
)

// FadeCurve 是淡变增益曲线。
type FadeCurve uint8

const (
	// FadeEqualPower 是等功率曲线：t∈[0,1] 时增益 = sin(πt/2)，两条同源曲线
	// 交叉叠加时 (sin)²+(cos)²=1，总能量（功率）恒定，听感最平稳。
	FadeEqualPower FadeCurve = iota
	// FadeLinear 是线性曲线：增益 = t，幅度线性变化。
	FadeLinear
)

const (
	// 淡变时长可调范围：0 表示不做淡变（显式值，不补默认）；上限 12s，
	// 够长到近似「缓入」。
	minFadeDuration = time.Duration(0)
	maxFadeDuration = 12 * time.Second
	// defaultFadeDuration 是设置页在偏好未保存时的默认值；player.New 也
	// 用它初始化淡变时长。显式的 0 不会被 normalized 覆盖。
	defaultFadeDuration = 2 * time.Second
	// pauseFadeCap 限制暂停淡出的最长时长，避免用户把交叠时长调得很大时
	// 暂停要等好几秒才真正停下（暂停是交互动作，反馈要及时）。
	pauseFadeCap = 600 * time.Millisecond
	// fadeTick 是淡变的步进粒度（每 tick 更新一次有效音量）。
	fadeTick = 15 * time.Millisecond
)

// CrossfadeSettings 是淡变设置。零值表示关闭、时长走默认、等功率曲线。
type CrossfadeSettings struct {
	Enabled  bool
	Duration time.Duration
	Curve    FadeCurve
}

// normalized 收敛到合法范围：时长钳到 [0,12s]，未知曲线回落到等功率。
// 显式 0 是合法值（不做淡变），不在这里补默认值；默认值由 UI/Player 初始化
// 决定，避免「用户选 0 秒却被静默改成 2 秒」。
func (s CrossfadeSettings) normalized() CrossfadeSettings {
	if s.Duration < minFadeDuration {
		s.Duration = minFadeDuration
	}
	if s.Duration > maxFadeDuration {
		s.Duration = maxFadeDuration
	}
	if s.Curve != FadeLinear {
		s.Curve = FadeEqualPower
	}
	return s
}

// fadeGain 返回曲线在进度 t 处的淡入增益（0→1）。t 越界时钳到端点。
func fadeGain(curve FadeCurve, t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	if curve == FadeLinear {
		return t
	}
	// 等功率：sin(π·t/2)。t 已被钳到 (0,1)，直接算即可。
	return math.Sin(t * math.Pi / 2)
}

// fadeOutGain 返回淡出增益（1→0），即淡入曲线的镜像 fadeGain(1-t)。
func fadeOutGain(curve FadeCurve, t float64) float64 {
	return fadeGain(curve, 1-t)
}
