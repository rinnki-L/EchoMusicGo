package player

// 均衡器（EQ）：在解码器出口、分析旁路之前，对交错 PCM 逐帧做 10 段
// peaking biquad + 前级增益 + 软限幅。不依赖、也不修改 MyGo。
//
// 设计要点：
//   - 频段中心、Q 值与上游 echo-audio（crates/echo-audio/src/dsp/basic.rs
//     的 EQ_FREQUENCIES / EQ_Q）一致：31…16000 Hz 共 10 段，Q=1.414。
//     每段是 RBJ peaking 滤波器，在中心频率处增益恰为设定 dB（A=10^(dB/40)，
//     |H(ω0)|=A²）。
//   - 每个声道维护各自一份滤波器状态（z1/z2）；换系数时只改系数、保留状态，
//     拖动滑杆不会因重置状态产生咔哒声。Seek/SetPosition 才清状态。
//   - 前级是 dB 线性增益；软限幅是无记忆软拐点，0.9 以下完全透明，之上平滑
//     压向 1.0，永不越过数字满幅，避免 EQ 增益叠加或正前级削波。
//   - 关闭 / 旁路 / 全部增益为 0 且前级为 0 时走直通（不分配滤波器，零开销）。
//
// 线程模型：eqDecoder.Read 在 MyGo 的解码 goroutine 上执行；SetEQ/SetPosition
// 可能来自 UI 线程，用 mu 串行化。处理本身就地改 buf，不额外分配。

import (
	"math"
	"sync"

	mygoaudio "github.com/egoist/mygo/audio"
)

const (
	// EQBands 是均衡器频段数（10 段）。
	EQBands = 10

	// eqQ 是各段 peaking 滤波器的 Q，与上游 echo-audio EQ_Q 一致。
	eqQ = 1.414

	// 增益与前级可调范围（dB）。
	eqMinGainDB   = -12.0
	eqMaxGainDB   = 12.0
	eqMinPreampDB = -24.0
	eqMaxPreampDB = 12.0

	// 软限幅：阈值以下透明，之上用 tanh 平滑压向天花板。
	eqLimitThreshold = 0.9
	eqLimitCeiling   = 1.0

	// eqBandMinAdjust 是「这一段的增益小到可以跳过」的阈值（dB）。
	eqBandMinAdjust = 0.05
)

// eqFrequencies 是 10 段中心频率（Hz），与上游 EQ_FREQUENCIES 逐字一致。
var eqFrequencies = [EQBands]float64{31, 62, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

// EQSettings 是均衡器配置。零值表示关闭、全部平直。
//
// Enabled 是总开关，Bypass 是临时旁路；两者关系等价于「开且未旁路」才处理。
// 分开是为了 UI 能同时给出开关和旁路两个控件。
type EQSettings struct {
	Enabled bool
	Bypass  bool
	Preamp  float64          // 前级增益（dB）
	Gains   [EQBands]float64 // 各段增益（dB）
}

// normalized 把各字段收敛到合法范围；NaN 视为 0。
func (s EQSettings) normalized() EQSettings {
	s.Preamp = clampEQ(s.Preamp, eqMinPreampDB, eqMaxPreampDB)
	for i := range s.Gains {
		s.Gains[i] = clampEQ(s.Gains[i], eqMinGainDB, eqMaxGainDB)
	}
	return s
}

// active 报告是否需要真正处理样本：关闭、旁路、或全平直时为 false。
func (s EQSettings) active() bool {
	if !s.Enabled || s.Bypass {
		return false
	}
	if math.Abs(s.Preamp) >= eqBandMinAdjust {
		return true
	}
	for _, g := range s.Gains {
		if math.Abs(g) >= eqBandMinAdjust {
			return true
		}
	}
	return false
}

// clampEQ 收敛到 [lo, hi]；NaN 回 0。
func clampEQ(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// dbToLinear 把 dB 转线性增益。
func dbToLinear(db float64) float64 {
	if db == 0 {
		return 1
	}
	return math.Pow(10, db/20)
}

// biquad 是一个二阶节，transposed direct form II（与上游 Biquad::process 同）。
type biquad struct {
	b0, b1, b2 float64
	a1, a2     float64
	z1, z2     float64
}

func (b *biquad) process(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		x = 0
	}
	y := b.b0*x + b.z1
	b.z1 = b.b1*x - b.a1*y + b.z2
	b.z2 = b.b2*x - b.a2*y
	if !finite(y) {
		b.z1, b.z2 = 0, 0
		return 0
	}
	return y
}

func (b *biquad) reset() { b.z1, b.z2 = 0, 0 }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// peakingCoeffs 返回归一化后的 RBJ peaking 系数，A=10^(gainDB/40)。
// 中心频率处 |H|=A²=10^(gainDB/20)，即设定 dB。
func peakingCoeffs(rate, freq, q, gainDB float64) (b0, b1, b2, a1, a2 float64) {
	A := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * freq / rate
	sin, cos := math.Sin(w0), math.Cos(w0)
	alpha := sin / (2 * q)

	nb0 := 1 + alpha*A
	nb1 := -2 * cos
	nb2 := 1 - alpha*A
	a0 := 1 + alpha/A
	na1 := -2 * cos
	na2 := 1 - alpha/A
	return nb0 / a0, nb1 / a0, nb2 / a0, na1 / a0, na2 / a0
}

// eqProcessor 是单个解码器的多声道滤波器组。
type eqProcessor struct {
	rate     int
	channels int
	preamp   float64 // 线性
	filters  [][EQBands]biquad
}

// newEQProcessor 构造并按 settings 计算系数。
func newEQProcessor(rate, channels int, settings EQSettings) *eqProcessor {
	if channels < 1 {
		channels = 1
	}
	p := &eqProcessor{rate: rate, channels: channels, filters: make([][EQBands]biquad, channels)}
	p.update(settings)
	return p
}

// update 重新计算系数。保留各声道的滤波器状态（z1/z2），避免实时调参时咔哒。
func (p *eqProcessor) update(settings EQSettings) {
	p.preamp = dbToLinear(settings.Preamp)
	nyquist := float64(p.rate) * 0.5
	var coef [EQBands]biquad
	for b := 0; b < EQBands; b++ {
		f := eqFrequencies[b]
		g := settings.Gains[b]
		if p.rate <= 0 || f >= nyquist || math.Abs(g) < eqBandMinAdjust {
			coef[b] = biquad{b0: 1} // 直通节
			continue
		}
		b0, b1, b2, a1, a2 := peakingCoeffs(float64(p.rate), f, eqQ, g)
		coef[b] = biquad{b0: b0, b1: b1, b2: b2, a1: a1, a2: a2}
	}
	for c := 0; c < p.channels; c++ {
		for b := 0; b < EQBands; b++ {
			// 只换系数，z1/z2 保持原值。
			z1, z2 := p.filters[c][b].z1, p.filters[c][b].z2
			p.filters[c][b] = coef[b]
			p.filters[c][b].z1, p.filters[c][b].z2 = z1, z2
		}
	}
}

// reset 清空所有滤波器状态（Seek 后调用，避免旧状态串到新位置）。
func (p *eqProcessor) reset() {
	for c := range p.filters {
		for b := range p.filters[c] {
			p.filters[c][b].reset()
		}
	}
}

// process 就地处理交错 PCM（每帧 channels 个样本）。前级 → 10 段 biquad → 软限幅。
func (p *eqProcessor) process(buf []float32) {
	ch := p.channels
	if ch < 1 || len(buf) < ch {
		return
	}
	gain := p.preamp
	for i := 0; i+ch <= len(buf); i += ch {
		for c := 0; c < ch; c++ {
			x := float64(buf[i+c]) * gain
			f := &p.filters[c]
			for b := 0; b < EQBands; b++ {
				x = f[b].process(x)
			}
			buf[i+c] = softLimit(float32(x))
		}
	}
}

// softLimit 是无记忆软限幅：阈值以下完全透明，之上用 tanh 平滑压向天花板，
// 输出永不超过 eqLimitCeiling。符号保持。
func softLimit(x float32) float32 {
	ax := x
	if ax < 0 {
		ax = -ax
	}
	const threshold = float32(eqLimitThreshold)
	const ceiling = float32(eqLimitCeiling)
	const span = ceiling - threshold
	if ax <= threshold {
		return x
	}
	y := threshold + span*float32(math.Tanh(float64((ax-threshold)/span)))
	if x < 0 {
		return -y
	}
	return y
}

// ---- 解码器包装 ----

// eqDecoder 包在真实解码器外面，Read 返回的 PCM 先过 EQ 再交给上层（分析旁路
// 与 MyGo 播放）。SetPosition 重置滤波状态。实现 mygoaudio.Decoder。
type eqDecoder struct {
	mygoaudio.Decoder

	mu       sync.Mutex
	proc     *eqProcessor
	settings EQSettings
}

// newEQDecoder 用给定设置包装解码器；设置不活跃时不建滤波器（直通）。
func newEQDecoder(d mygoaudio.Decoder, settings EQSettings) *eqDecoder {
	e := &eqDecoder{Decoder: d, settings: settings.normalized()}
	if e.settings.active() {
		e.proc = newEQProcessor(d.SampleRate(), d.Channels(), e.settings)
	}
	return e
}

func (e *eqDecoder) Read(buf []float32) (int, error) {
	n, err := e.Decoder.Read(buf)
	if n > 0 {
		e.mu.Lock()
		if e.proc != nil {
			e.proc.process(buf[:n])
		}
		e.mu.Unlock()
	}
	return n, err
}

func (e *eqDecoder) SetPosition(frame int64) error {
	e.mu.Lock()
	if e.proc != nil {
		e.proc.reset()
	}
	e.mu.Unlock()
	return e.Decoder.SetPosition(frame)
}

// setSettings 更新 EQ 设置（来自 UI 线程）；系数热更新、保留滤波状态，
// 从不活跃切到活跃时新建处理器，反之释放。
func (e *eqDecoder) setSettings(settings EQSettings) {
	settings = settings.normalized()
	e.mu.Lock()
	defer e.mu.Unlock()
	e.settings = settings
	if !settings.active() {
		e.proc = nil
		return
	}
	if e.proc == nil {
		e.proc = newEQProcessor(e.Decoder.SampleRate(), e.Decoder.Channels(), settings)
		return
	}
	e.proc.update(settings)
}

// ---- Player 侧接口 ----

// SetEQ 设置均衡器。设置会记忆在 Player 上，切歌（Open）时自动重应用到新音源；
// 变化立即作用于当前正在播放的解码器。
func (p *Player) SetEQ(settings EQSettings) {
	settings = settings.normalized()
	p.mu.Lock()
	p.eq = settings
	eqd := p.eqd
	p.mu.Unlock()
	if eqd != nil {
		eqd.setSettings(settings)
	}
}

// EQ 返回当前均衡器设置。
func (p *Player) EQ() EQSettings {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.eq
}

// EQEnabled 报告均衡器当前是否真正生效（已开启且未旁路）。
func (p *Player) EQEnabled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.eq.Enabled && !p.eq.Bypass
}

// SetEQEnabled 设置总开关，保留其余设置。
func (p *Player) SetEQEnabled(on bool) {
	s := p.EQ()
	s.Enabled = on
	p.SetEQ(s)
}

// SetEQBypass 设置临时旁路，保留其余设置。
func (p *Player) SetEQBypass(on bool) {
	s := p.EQ()
	s.Bypass = on
	p.SetEQ(s)
}
