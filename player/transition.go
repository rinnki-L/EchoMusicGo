package player

// 淡变（crossfade / fade-in·out）增益曲线与设置。
//
// 语义移植自上游 echo-audio/src/transition/{mixer,decide,plan}.rs 的
// 「用一条增益曲线把音量从 0 抬到 1（淡入）或从 1 压到 0（淡出）」部分：
// 等功率曲线（equal-power，sin(πt/2)，淡入淡出叠加时总能量恒定）与线性
// 曲线。上游的「两首同时解码、交叠混音」在本仓库的播放架构里做不到忠实——
// 自动续播的取源契约（NextFunc）在曲目自然播完时才解析下一首（带写历史/
// 切归属/更新系统媒体面板等副作用），提前到曲末之前预触发会把「正在播放」
// 状态提前切到下一首。因此这里只做「单解码 + 边界淡变」的最小可用版：
// 换曲时新曲以所选曲线在可配置时长内淡入、暂停时淡出。真正的双轨交叠淡变
// 需要重做续播契约，见 docs/architecture/09-manual-checklist.md 的待验说明。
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
	// 淡变时长可调范围：0 表示不做淡变；上限 12s，够长到近似「缓入」。
	minFadeDuration = time.Duration(0)
	maxFadeDuration = 12 * time.Second
	// defaultFadeDuration 是开启淡变且未指定时长时的默认值。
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

// normalized 收敛到合法范围：时长钳到 [0,12s]，开启但时长 <=0 时补默认值，
// 未知曲线回落到等功率。
func (s CrossfadeSettings) normalized() CrossfadeSettings {
	if s.Duration < minFadeDuration {
		s.Duration = minFadeDuration
	}
	if s.Duration > maxFadeDuration {
		s.Duration = maxFadeDuration
	}
	if s.Enabled && s.Duration <= 0 {
		s.Duration = defaultFadeDuration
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
