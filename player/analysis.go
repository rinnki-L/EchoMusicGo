package player

// 解码器出口旁路 PCM 的分析（移植自 Cloudy 1.4.2 internal/player/analysis.go，
// AGPL-3.0）。Cloudy 把分析接在它自家流的解码循环里；本仓库不改 MyGo 模块，
// 因此改成在 `tapDecoder`（见 player.go）的 Read 出口旁路：
//
//   - 打开音源时用 `mygoaudio.NewDecoder(st)` 拿到真实解码器，套一层 tapDecoder，
//     再交给 `mygoaudio.NewPlayer`。播放路径仍是 MyGo 原生，只是每次解码出的
//     PCM 帧被同步喂给分析器。没有 cgo，也没有二次网络请求（仍是同一个 stream）。
//   - 分析只在 `SetAnalyzing(true)` 时进行（Cloudy 同样只在分析页开启），
//     不看不分配环形缓冲之外的常驻结构。
//
// 输出与 Cloudy 一致：AnBands(=64) 个按音高均匀分布（30 Hz–16 kHz）的频段电平、
// 每声道 RMS、峰值、声道相关度，以及 150 Hz 以下的低频包络（找拍子用）。
// 另提供 LUFS（ITU-R BS.1770 / EBU R128）、音分（chroma，推调性）、低频历史
// （推 BPM）等读法，供分析页使用。

import (
	"math"
	"math/cmplx"
	"sync"
	"sync/atomic"
)

const (
	// AnBands 是每声道频谱的频段数。
	AnBands = 64
	// fftSize 是每次分析的分块帧数（与 Cloudy 相同）。
	fftSize = 1024
	// anSlots 是环形缓冲保留的分块数：44.1 kHz 下约 11.9 s，够算节奏。
	anSlots = 512
	// anKeySize 是测音分用的帧数（低频音高需要更高分辨率）。
	anKeySize = 4096
)

// analyzing 表示是否测量分析（由分析页开关）。
var analyzing atomic.Bool

// SetAnalyzing 开/关分析测量。
func SetAnalyzing(on bool) { analyzing.Store(on) }

// Analyzing 报告是否正在测量分析（测试与接线自检用）。
func Analyzing() bool { return analyzing.Load() }

// Analysis 是一个分块测到的东西。
type Analysis struct {
	// L、R 是每声道各频段电平，低到高，30 Hz–16 kHz 按音高均匀，0–1。
	L, R [AnBands]float32
	// RmsL、RmsR 是每声道均方根，满幅为 1。
	RmsL, RmsR float32
	// Peak 是两声道最大采样值，满幅为 1。
	Peak float32
	// Corr 是两声道相关度：1 相同（单声道）、0 无关、-1 反相。
	Corr float32
	// Low 是 150 Hz 以下低频，0–1，拍子所在。
	Low float32
}

type anSlot struct {
	chunk int64
	l, r  [AnBands]uint8
	rmsL  float32
	rmsR  float32
	peak  float32
	corr  float32
	low   float32
	kms   float32 // 该分块的 K 加权均方（K 加权后两声道求和），响度用
}

type analyzer struct {
	mu     sync.RWMutex
	slots  []anSlot
	edges  [AnBands + 1]int
	fl, fr []complex128

	kPre, kRLB [5]float64
	kState     [2][2][4]float64

	keyAcc   []float32
	keyWin   []float32
	keyFFT   []complex128
	keyClass []int8
	chroma   [12]float64
	keyN     int
	rate     int

	// 积分响度：把分块的 K 加权均方累计成 100 ms 一步，供分析页显示
	// 「已测」整段响度。只统计分析开启期间真正听过的部分，不是离线扫全曲。
	loudSteps  []float64
	loudAcc    float64 // 当前步累计的均方
	loudFrames int     // 当前步累计的帧数
	loudStep   int     // 一步的帧数（100 ms）
}

func newAnalyzer(rate int) *analyzer {
	an := &analyzer{
		slots: make([]anSlot, anSlots),
		fl:    make([]complex128, fftSize),
		fr:    make([]complex128, fftSize),
		rate:  rate,
		// 100 ms 一步，与 loudMeter 的积分口径一致。
		loudStep: max(1, rate/10),
	}
	for i := range an.slots {
		an.slots[i].chunk = -1
	}
	lo, hi := math.Log(30), math.Log(16000)
	for i := range an.edges {
		f := math.Exp(lo + (hi-lo)*float64(i)/AnBands)
		an.edges[i] = max(1, min(fftSize/2-1, int(f*fftSize/float64(rate))))
	}
	for i := 1; i < len(an.edges); i++ {
		an.edges[i] = max(an.edges[i], an.edges[i-1]+1)
	}
	km := newLoudMeter(rate, 2)
	an.kPre, an.kRLB = km.preB, km.rlbB
	an.keyAcc = make([]float32, 0, anKeySize)
	an.keyWin = make([]float32, anKeySize)
	an.keyFFT = make([]complex128, anKeySize)
	an.keyClass = make([]int8, anKeySize/2)
	for i := range an.keyWin {
		an.keyWin[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(anKeySize-1)))
	}
	for k := range an.keyClass {
		an.keyClass[k] = -1
		f := float64(k) * float64(rate) / anKeySize
		if f < 190 || f > 4200 {
			continue
		}
		midi := 69 + 12*math.Log2(f/440)
		an.keyClass[k] = int8((int(math.Round(midi))%12 + 12) % 12)
	}
	return an
}

// lowBands 是 150 Hz 以下的频段数。
var lowBands = max(1, int(math.Ceil(AnBands*math.Log(150.0/30)/math.Log(16000.0/30))))

func absF32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// analyze 测一段 l、r（各 fftSize 帧，已按 window 加窗）。
func (an *analyzer) analyze(chunk int64, l, r []float32, window *[fftSize]float32) {
	var sl, sr, slr float64
	var peak float32
	for i := 0; i < fftSize; i++ {
		a, b := l[i], r[i]
		sl += float64(a * a)
		sr += float64(b * b)
		slr += float64(a * b)
		peak = max(peak, absF32(a), absF32(b))
		an.fl[i] = complex(float64(a*window[i]), 0)
		an.fr[i] = complex(float64(b*window[i]), 0)
	}
	fft(an.fl)
	fft(an.fr)
	slot := anSlot{chunk: chunk, peak: peak}
	var kms float64
	for c, x := range [2][]float32{l[:fftSize], r[:fftSize]} {
		st := &an.kState[c]
		for _, v := range x {
			y := kStage(&an.kRLB, &st[1], kStage(&an.kPre, &st[0], float64(v)))
			kms += y * y
		}
	}
	slot.kms = float32(kms / fftSize)
	an.pitch(l[:fftSize], r[:fftSize])
	slot.rmsL = float32(math.Sqrt(sl / fftSize))
	slot.rmsR = float32(math.Sqrt(sr / fftSize))
	if den := math.Sqrt(sl * sr); den > 1e-9 {
		slot.corr = float32(slr / den)
	}
	level := func(x []complex128, b int) float64 {
		var sum float64
		for k := an.edges[b]; k < an.edges[b+1]; k++ {
			sum += cmplx.Abs(x[k])
		}
		mag := sum / float64(an.edges[b+1]-an.edges[b]) / (fftSize / 4)
		mag *= 1 + float64(b)/24
		db := 20 * math.Log10(mag+1e-9)
		return math.Max(0, math.Min(1, (db+62)/70))
	}
	var low float64
	for b := range AnBands {
		vl, vr := level(an.fl, b), level(an.fr, b)
		slot.l[b], slot.r[b] = uint8(vl*255+0.5), uint8(vr*255+0.5)
		if b < lowBands {
			low += (vl + vr) / 2
		}
	}
	slot.low = float32(low / float64(lowBands))
	an.mu.Lock()
	an.slots[chunk%anSlots] = slot
	an.loudAcc += kms
	an.loudFrames += fftSize
	if an.loudFrames >= an.loudStep {
		an.loudSteps = append(an.loudSteps, an.loudAcc/float64(an.loudFrames))
		an.loudAcc, an.loudFrames = 0, 0
	}
	an.mu.Unlock()
}

// integratedLoudness 返回已测部分的积分响度（LUFS）与相对 -18 LUFS 的增益。
func (an *analyzer) integratedLoudness() (lufs, gain float64, ok bool) {
	an.mu.RLock()
	steps := append([]float64(nil), an.loudSteps...)
	an.mu.RUnlock()
	lufs, ok = integratedOfSteps(steps)
	if !ok {
		return 0, 0, false
	}
	return lufs, loudRef - lufs, true
}

func (an *analyzer) pitch(l, r []float32) {
	for i := range l {
		an.keyAcc = append(an.keyAcc, (l[i]+r[i])/2)
	}
	if len(an.keyAcc) < anKeySize {
		return
	}
	for i, v := range an.keyAcc {
		an.keyFFT[i] = complex(float64(v*an.keyWin[i]), 0)
	}
	an.keyAcc = an.keyAcc[:0]
	fft(an.keyFFT)
	var cls [12]float64
	var top float64
	for k, c := range an.keyClass {
		if c < 0 {
			continue
		}
		m := cmplx.Abs(an.keyFFT[k])
		cls[c] += m * m
	}
	for _, v := range cls {
		top = max(top, v)
	}
	if top < 1e-6 {
		return
	}
	an.mu.Lock()
	for c, v := range cls {
		an.chroma[c] += math.Sqrt(v / top)
	}
	an.keyN++
	an.mu.Unlock()
}

func (an *analyzer) loudness(last int64, n int) (float64, bool) {
	an.mu.RLock()
	defer an.mu.RUnlock()
	var sum float64
	for c := last - int64(n) + 1; c <= last; c++ {
		if c < 0 || an.slots[c%anSlots].chunk != c {
			return 0, false
		}
		sum += float64(an.slots[c%anSlots].kms)
	}
	return sum / float64(n), true
}

func (an *analyzer) peakOver(last int64, n int) float32 {
	an.mu.RLock()
	defer an.mu.RUnlock()
	var p float32
	for c := max(0, last-int64(n)+1); c <= last; c++ {
		if s := &an.slots[c%anSlots]; s.chunk == c {
			p = max(p, s.peak)
		}
	}
	return p
}

func (an *analyzer) at(chunk int64) (Analysis, bool) {
	if chunk < 0 {
		return Analysis{}, false
	}
	an.mu.RLock()
	defer an.mu.RUnlock()
	s := &an.slots[chunk%anSlots]
	if s.chunk != chunk {
		return Analysis{}, false
	}
	out := Analysis{RmsL: s.rmsL, RmsR: s.rmsR, Peak: s.peak, Corr: s.corr, Low: s.low}
	for b := range AnBands {
		out.L[b], out.R[b] = float32(s.l[b])/255, float32(s.r[b])/255
	}
	return out, true
}

func (an *analyzer) lows(last int64, dst []float32) int {
	an.mu.RLock()
	defer an.mu.RUnlock()
	n := 0
	for i := len(dst) - 1; i >= 0; i-- {
		c := last - int64(len(dst)-1-i)
		if c < 0 || an.slots[c%anSlots].chunk != c {
			break
		}
		dst[i] = an.slots[c%anSlots].low
		n++
	}
	return n
}

// fft transforms x in place; len(x) is a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := 0; k < size/2; k++ {
				a, b := x[start+k], x[start+k+size/2]*wk
				x[start+k], x[start+k+size/2] = a+b, a-b
				wk *= w
			}
		}
	}
}

// ---- 播放器侧读法 ----

// analyzerNow 返回当前分析器与正在播放的分块号；没有测量或未播放时 nil。
func (p *Player) analyzerNow() (*analyzer, int64) {
	p.mu.Lock()
	inner, tap := p.inner, p.tap
	p.mu.Unlock()
	if inner == nil || tap == nil || !inner.Playing() {
		return nil, 0
	}
	an := tap.currentAnalyzer()
	if an == nil {
		return nil, 0
	}
	frame := int64(p.Position().Seconds() * float64(tap.rate))
	return an, frame / fftSize
}

// Analysis 返回正在播放那一段的分析，若已测量。
func (p *Player) Analysis() (Analysis, bool) {
	an, chunk := p.analyzerNow()
	if an == nil {
		return Analysis{}, false
	}
	return an.at(chunk)
}

// AnalysisLows 把截至当前分块的低频历史填进 dst（旧→新），返回测到的条数
// 与每秒分块数。
func (p *Player) AnalysisLows(dst []float32) (n int, perSecond float64) {
	an, chunk := p.analyzerNow()
	if an == nil {
		return 0, 0
	}
	return an.lows(chunk, dst), float64(an.rate) / fftSize
}

// AnalysisBandHz 返回第 b 段中心频率；未测量返回 0。
func (p *Player) AnalysisBandHz(b int) float32 {
	an, _ := p.analyzerNow()
	if an == nil || b < 0 || b >= AnBands {
		return 0
	}
	mid := float32(an.edges[b]+an.edges[b+1]) / 2
	return mid * float32(an.rate) / fftSize
}

// AnalysisLoudness 返回 LUFS：瞬时（最近 0.4 s）与短期（最近 3 s）；未测全则 false。
func (p *Player) AnalysisLoudness() (momentary, shortTerm float64, ok bool) {
	an, chunk := p.analyzerNow()
	if an == nil {
		return 0, 0, false
	}
	per := float64(an.rate) / fftSize
	m, ok1 := an.loudness(chunk, max(1, int(math.Round(0.4*per))))
	s, ok2 := an.loudness(chunk, min(anSlots-1, int(math.Round(3*per))))
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	lufs := func(ms float64) float64 {
		if ms <= 1e-12 {
			return -70
		}
		return max(-70, lufsOf(ms))
	}
	return lufs(m), lufs(s), true
}

// AnalysisPeak 返回最近 d 秒的最大采样值（满幅为 1，音量前）。
func (p *Player) AnalysisPeak(seconds float64) float32 {
	an, chunk := p.analyzerNow()
	if an == nil {
		return 0
	}
	return an.peakOver(chunk, max(1, int(seconds*float64(an.rate)/fftSize)))
}

// AnalysisChroma 返回截至当前的各音级能量（C 起）与测得秒数。
func (p *Player) AnalysisChroma() ([12]float32, float64) {
	an, _ := p.analyzerNow()
	var out [12]float32
	if an == nil {
		return out, 0
	}
	an.mu.RLock()
	defer an.mu.RUnlock()
	if an.keyN == 0 {
		return out, 0
	}
	for c, v := range an.chroma {
		out[c] = float32(v / float64(an.keyN))
	}
	return out, float64(an.keyN) * anKeySize / float64(an.rate)
}

// AnalysisIntegratedLoudness 返回分析开启期间已测部分的积分响度（LUFS）
// 与相对 -18 LUFS 的增益；数据不足或全静音时 ok=false。
// 它不是离线扫全曲的「整首响度」，而是听到哪里算到哪里。
func (p *Player) AnalysisIntegratedLoudness() (lufs, gain float64, ok bool) {
	p.mu.Lock()
	tap := p.tap
	p.mu.Unlock()
	if tap == nil {
		return 0, 0, false
	}
	an := tap.currentAnalyzer()
	if an == nil {
		return 0, 0, false
	}
	return an.integratedLoudness()
}

// SourceFormat 返回正在播放音源的采样率与位深（位深未知时为 0）。
func (p *Player) SourceFormat() (rate, bits int) {
	p.mu.Lock()
	tap := p.tap
	p.mu.Unlock()
	if tap == nil {
		return 0, 0
	}
	return tap.rate, 0
}

// ---- 响度（ITU-R BS.1770 / EBU R128） ----

type loudMeter struct {
	channels int
	pre, rlb [][4]float64
	preB     [5]float64
	rlbB     [5]float64

	step  int
	n     int
	sum   float64
	steps []float64
	peak  float64
}

func newLoudMeter(rate, channels int) *loudMeter {
	m := &loudMeter{channels: channels, pre: make([][4]float64, channels), rlb: make([][4]float64, channels)}
	m.step = max(1, rate/10)
	fs := float64(rate)
	f0, gain, q := 1681.974450955533, 3.999843853973347, 0.7071752369554196
	k := math.Tan(math.Pi * f0 / fs)
	vh := math.Pow(10, gain/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/q + k*k
	m.preB = [5]float64{(vh + vb*k/q + k*k) / a0, 2 * (k*k - vh) / a0, (vh - vb*k/q + k*k) / a0, 2 * (k*k - 1) / a0, (1 - k/q + k*k) / a0}
	f0, q = 38.13547087602444, 0.5003270373238773
	k = math.Tan(math.Pi * f0 / fs)
	a0 = 1 + k/q + k*k
	m.rlbB = [5]float64{1, -2, 1, 2 * (k*k - 1) / a0, (1 - k/q + k*k) / a0}
	return m
}

func kStage(c *[5]float64, s *[4]float64, x float64) float64 {
	y := c[0]*x + c[1]*s[0] + c[2]*s[1] - c[3]*s[2] - c[4]*s[3]
	s[1], s[0] = s[0], x
	s[3], s[2] = s[2], y
	return y
}

func (m *loudMeter) feed(samples []float32) {
	ch := m.channels
	for i := 0; i+ch <= len(samples); i += ch {
		for c := 0; c < ch; c++ {
			x := float64(samples[i+c])
			if a := math.Abs(x); a > m.peak {
				m.peak = a
			}
			if c >= 2 {
				continue
			}
			y := kStage(&m.rlbB, &m.rlb[c], kStage(&m.preB, &m.pre[c], x))
			m.sum += y * y
		}
		if m.n++; m.n == m.step {
			m.steps = append(m.steps, m.sum/float64(m.step))
			m.n, m.sum = 0, 0
		}
	}
}

func lufsOf(power float64) float64 { return -0.691 + 10*math.Log10(power) }

// loudRef 是均衡的参考响度（LUFS）：增益把曲目拉向它。
const loudRef = -18.0

// integratedOfSteps 按 EBU R128 的 -70 绝对门限与 -10 LU 相对门限，
// 从 100 ms 步长的均方求积分响度。
func integratedOfSteps(steps []float64) (float64, bool) {
	var blocks []float64
	for i := 0; i+4 <= len(steps); i++ {
		blocks = append(blocks, (steps[i]+steps[i+1]+steps[i+2]+steps[i+3])/4)
	}
	var sum float64
	var n int
	for _, b := range blocks {
		if b > 0 && lufsOf(b) > -70 {
			sum += b
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	relative := lufsOf(sum/float64(n)) - 10
	sum, n = 0, 0
	for _, b := range blocks {
		if b > 0 && lufsOf(b) > -70 && lufsOf(b) > relative {
			sum += b
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return lufsOf(sum / float64(n)), true
}

// IntegratedLUFS 返回整段的积分响度（LUFS），太短或太静则 ok=false。
// 供测试与「整首响度」使用。
func (m *loudMeter) integrated() (float64, bool) {
	steps := m.steps
	if m.n > m.step/2 {
		steps = append(steps, m.sum/float64(m.n))
	}
	return integratedOfSteps(steps)
}

// ---- 节奏（BPM） ----

// TempoOf 从 lows（每秒 per 个分块，旧→新）找拍子重复最多的滞后，偏向 120 附近。
// 数据不足或无拍返回 false。导出给界面层复用。
func TempoOf(lows []float32, per float64) (float32, bool) {
	n := len(lows)
	if per <= 0 || float64(n) < per*5 {
		return 0, false
	}
	x := make([]float64, n)
	var mean float64
	for i := 1; i < n; i++ {
		x[i] = math.Max(0, float64(lows[i]-lows[i-1]))
		mean += x[i]
	}
	mean /= float64(n)
	var r0 float64
	for i := range x {
		x[i] -= mean
		r0 += x[i] * x[i]
	}
	if r0 < 1e-6 {
		return 0, false
	}
	r0 /= float64(n)
	lagMin := max(2, int(per*60/200))
	lagMax := min(n-20, int(math.Ceil(per*60/60)))
	if lagMax <= lagMin+1 {
		return 0, false
	}
	r := make([]float64, lagMax+2)
	for lag := lagMin - 1; lag <= lagMax+1; lag++ {
		var s float64
		for i := lag; i < n; i++ {
			s += x[i] * x[i-lag]
		}
		r[lag] = s / float64(n-lag)
	}
	best, bestScore := -1, -1.0
	for lag := lagMin; lag <= lagMax; lag++ {
		if r[lag] < r[lag-1] || r[lag] < r[lag+1] {
			continue
		}
		o := math.Log2(per * 60 / float64(lag) / 120)
		if score := r[lag] / r0 * math.Exp(-0.5*(o/0.8)*(o/0.8)); score > bestScore {
			best, bestScore = lag, score
		}
	}
	if best < 0 || r[best]/r0 < 0.1 {
		return 0, false
	}
	a, b, c := r[best-1], r[best], r[best+1]
	off := 0.0
	if den := a - 2*b + c; den != 0 {
		off = math.Max(-0.5, math.Min(0.5, 0.5*(a-c)/den))
	}
	return float32(per * 60 / (float64(best) + off)), true
}

// KeyOf 用 Krumhansl-Schmuckler 从 chroma（C 起）推最可能的调名与把握。
func KeyOf(chroma [12]float32) (name string, sure float32) {
	corr := func(prof *[12]float64, tonic int) float64 {
		var mx, my float64
		for i := 0; i < 12; i++ {
			mx += float64(chroma[(tonic+i)%12])
			my += prof[i]
		}
		mx, my = mx/12, my/12
		var sxy, sxx, syy float64
		for i := 0; i < 12; i++ {
			x, y := float64(chroma[(tonic+i)%12])-mx, prof[i]-my
			sxy += x * y
			sxx += x * x
			syy += y * y
		}
		if sxx <= 0 || syy <= 0 {
			return 0
		}
		return sxy / math.Sqrt(sxx*syy)
	}
	best, next := -2.0, -2.0
	for tonic := 0; tonic < 12; tonic++ {
		for minor, prof := range [2]*[12]float64{&keyMajor, &keyMinor} {
			r := corr(prof, tonic)
			if r > best {
				best, next = r, best
				if minor == 0 {
					name = majorNames[tonic] + " 大调"
				} else {
					name = minorNames[tonic] + " 小调"
				}
			} else if r > next {
				next = r
			}
		}
	}
	if best < 0.3 {
		return "", 0
	}
	return name, float32(best - next)
}

var (
	keyMajor = [12]float64{6.35, 2.23, 3.48, 2.33, 4.38, 4.09, 2.52, 5.19, 2.39, 3.66, 2.29, 2.88}
	keyMinor = [12]float64{6.33, 2.68, 3.52, 5.38, 2.60, 3.53, 2.54, 4.75, 3.98, 2.69, 3.34, 3.17}

	majorNames = [12]string{"C", "D♭", "D", "E♭", "E", "F", "F♯", "G", "A♭", "A", "B♭", "B"}
	minorNames = [12]string{"C", "C♯", "D", "E♭", "E", "F", "F♯", "G", "G♯", "A", "B♭", "B"}
)
