package player

import (
	"io"
	"math"
	"math/rand"
	"testing"
)

// stubDecoder 是内存里的 Decoder，供 eqDecoder 行为测试。
type stubDecoder struct {
	data []float32
	pos  int
	rate int
	ch   int
}

func (d *stubDecoder) SampleRate() int { return d.rate }
func (d *stubDecoder) Channels() int   { return d.ch }
func (d *stubDecoder) Len() int64      { return int64(len(d.data) / d.ch) }
func (d *stubDecoder) Read(buf []float32) (int, error) {
	if d.pos >= len(d.data) {
		return 0, io.EOF
	}
	n := copy(buf, d.data[d.pos:])
	d.pos += n
	return n, nil
}
func (d *stubDecoder) SetPosition(frame int64) error {
	d.pos = int(frame) * d.ch
	return nil
}

// sineGainDB 测量均衡器在 freq 处对正弦的稳态增益（dB）。
// 用 1 声道，3 秒正弦，取后半段避免起始暂态；增益 = 输出均方/输入均方。
func sineGainDB(rate int, settings EQSettings, freq float64) float64 {
	const secs = 3.0
	n := int(float64(rate) * secs)
	in := make([]float32, n)
	for i := range in {
		in[i] = float32(0.1 * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
	}
	out := append([]float32(nil), in...)
	proc := newEQProcessor(rate, 1, settings)
	proc.process(out)
	start := n / 2
	var si, so float64
	for i := start; i < n; i++ {
		si += float64(in[i]) * float64(in[i])
		so += float64(out[i]) * float64(out[i])
	}
	if si == 0 {
		return 0
	}
	return 10 * math.Log10(so/si)
}

// TestEQFrequencyResponsePerBand 用正弦逐段验证：单独给某段 +6/-6 dB，在该段
// 中心频率测得增益应与设定值一致（±0.5 dB）。这等价于对 10 段做一次离散扫频。
func TestEQFrequencyResponsePerBand(t *testing.T) {
	for _, rate := range []int{44100, 48000} {
		for b := 0; b < EQBands; b++ {
			for _, want := range []float64{6, -6} {
				var s EQSettings
				s.Enabled = true
				s.Gains[b] = want
				got := sineGainDB(rate, s, eqFrequencies[b])
				if math.Abs(got-want) > 0.5 {
					t.Errorf("rate=%d band=%d (%g Hz) want %+.1f dB, got %+.2f dB",
						rate, b, eqFrequencies[b], want, got)
				}
			}
		}
	}
}

// TestEQNeighbourBandsUntouched 验证：给一段 +6 dB 时，其相邻段中心几乎不受影响
// （Q=1.414 的 peaking 在倍频程处衰减足够）。
func TestEQNeighbourBandsUntouched(t *testing.T) {
	const rate = 48000
	var s EQSettings
	s.Enabled = true
	s.Gains[5] = 6 // 1 kHz
	// 500 Hz 与 2 kHz 是相邻段，测得增益应远小于 6 dB。
	for _, f := range []float64{500, 2000} {
		if got := sineGainDB(rate, s, f); math.Abs(got) > 2.0 {
			t.Errorf("neighbour %g Hz leaked %+.2f dB (want within 2 dB)", f, got)
		}
	}
}

// TestEQPreampGain 前级增益（dB）应线性作用在信号上（未触限幅时）。
func TestEQPreampGain(t *testing.T) {
	const rate = 48000
	for _, want := range []float64{6, -6, 12} {
		var s EQSettings
		s.Enabled = true
		s.Preamp = want
		if got := sineGainDB(rate, s, 1000); math.Abs(got-want) > 0.3 {
			t.Errorf("preamp want %+.1f dB, got %+.2f dB", want, got)
		}
	}
}

// TestEQSoftLimiterBounds 大信号经前级放大后仍不越数字满幅，且恒为有限值。
func TestEQSoftLimiterBounds(t *testing.T) {
	const rate = 48000
	var s EQSettings
	s.Enabled = true
	s.Preamp = 12
	buf := make([]float32, rate) // 1 秒立体声
	for i := 0; i < rate/2; i++ {
		v := float32(0.8 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
		buf[2*i], buf[2*i+1] = v, v
	}
	newEQProcessor(rate, 2, s).process(buf)
	for i, v := range buf {
		if !finite(float64(v)) {
			t.Fatalf("sample %d not finite: %v", i, v)
		}
		if v > 1.0001 || v < -1.0001 {
			t.Fatalf("sample %d out of range: %v", i, v)
		}
	}
}

// TestEQSoftLimiterTransparent 阈值以下完全透明。
func TestEQSoftLimiterTransparent(t *testing.T) {
	for _, v := range []float32{0, 0.1, -0.3, 0.89, -0.89} {
		if got := softLimit(v); got != v {
			t.Errorf("softLimit(%v) = %v, want unchanged", v, got)
		}
	}
	// 超过阈值：有界、单调不越界。
	for _, v := range []float32{0.95, 1.5, 8, -2, -8} {
		got := softLimit(v)
		if !finite(float64(got)) || math.Abs(float64(got)) > 1.0001 {
			t.Errorf("softLimit(%v) = %v out of bounds", v, got)
		}
	}
}

// TestEQWhiteNoiseGainTrend 白噪激励：全段提升应变响，全段衰减应变轻，且始终有界。
func TestEQWhiteNoiseGainTrend(t *testing.T) {
	const rate = 48000
	rng := rand.New(rand.NewSource(1))
	base := make([]float32, rate)
	for i := range base {
		base[i] = float32((rng.Float64()*2 - 1) * 0.05)
	}
	rms := func(b []float32) float64 {
		var s float64
		for _, v := range b {
			s += float64(v) * float64(v)
		}
		return math.Sqrt(s / float64(len(b)))
	}
	run := func(allGain float64) []float32 {
		var s EQSettings
		s.Enabled = true
		for i := range s.Gains {
			s.Gains[i] = allGain
		}
		out := append([]float32(nil), base...)
		newEQProcessor(rate, 1, s).process(out)
		for _, v := range out {
			if !finite(float64(v)) || math.Abs(float64(v)) > 1.0001 {
				t.Fatalf("white noise gain %v produced non-finite/out-of-range %v", allGain, v)
			}
		}
		return out
	}
	r0 := rms(base)
	if rb := rms(run(6)); rb <= r0 {
		t.Errorf("boosted all bands rms %.4f should exceed %.4f", rb, r0)
	}
	if rc := rms(run(-6)); rc >= r0 {
		t.Errorf("cut all bands rms %.4f should be below %.4f", rc, r0)
	}
}

// TestEQSweepStaysFinite 正弦扫频（20 Hz–20 kHz）经过一段加权 EQ 后保持有限、有界。
func TestEQSweepStaysFinite(t *testing.T) {
	const rate = 48000
	const secs = 2.0
	n := int(rate * secs)
	var s EQSettings
	s.Enabled = true
	s.Gains = [EQBands]float64{4, 3, 1, 0, -2, 0, 1, 2, 3, 4}
	buf := make([]float32, n*2)
	phase := 0.0
	for i := 0; i < n; i++ {
		frac := float64(i) / float64(n)
		f := 20 + (20000-20)*frac
		v := float32(0.3 * math.Sin(phase))
		buf[2*i], buf[2*i+1] = v, v
		phase += 2 * math.Pi * f / float64(rate)
	}
	newEQProcessor(rate, 2, s).process(buf)
	for i, v := range buf {
		if !finite(float64(v)) {
			t.Fatalf("sweep sample %d not finite: %v", i, v)
		}
		if v > 1.0001 || v < -1.0001 {
			t.Fatalf("sweep sample %d out of range: %v", i, v)
		}
	}
}

// TestEQDecoderIdentityWhenInactive 关闭 / 旁路 / 全平直时，eqDecoder 原样透传。
func TestEQDecoderIdentityWhenInactive(t *testing.T) {
	input := []float32{0.1, -0.2, 0.3, -0.4, 0.5, -0.6}
	cases := map[string]EQSettings{
		"disabled":       {},
		"enabled-flat":   {Enabled: true},
		"bypassed-boost": {Enabled: true, Bypass: true, Gains: [EQBands]float64{12, 12, 12, 12, 12, 12, 12, 12, 12, 12}},
	}
	for name, s := range cases {
		d := &stubDecoder{data: append([]float32(nil), input...), rate: 48000, ch: 2}
		e := newEQDecoder(d, s)
		buf := make([]float32, len(input))
		n, err := e.Read(buf)
		if err != nil && err != io.EOF {
			t.Fatalf("%s: Read err %v", name, err)
		}
		if n != len(input) {
			t.Fatalf("%s: read %d, want %d", name, n, len(input))
		}
		for i := range input {
			if buf[i] != input[i] {
				t.Fatalf("%s: sample %d changed: %v -> %v", name, i, input[i], buf[i])
			}
		}
	}
}

// TestEQDecoderSeekResetsState 处理一段后 Seek 应清空滤波状态并转发给底层。
func TestEQDecoderSeekResetsState(t *testing.T) {
	const rate = 48000
	const frames = 4096
	d := &stubDecoder{data: make([]float32, frames*2), rate: rate, ch: 2}
	for i := 0; i < frames; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/float64(rate)))
		d.data[2*i], d.data[2*i+1] = v, v
	}
	var s EQSettings
	s.Enabled = true
	s.Gains[5] = 9
	e := newEQDecoder(d, s)
	buf := make([]float32, 2048)
	if _, err := e.Read(buf); err != nil && err != io.EOF {
		t.Fatalf("Read err: %v", err)
	}

	e.mu.Lock()
	if e.proc == nil {
		e.mu.Unlock()
		t.Fatal("active settings should build a processor")
	}
	nonZero := false
	for c := range e.proc.filters {
		for b := range e.proc.filters[c] {
			f := &e.proc.filters[c][b]
			if f.z1 != 0 || f.z2 != 0 {
				nonZero = true
			}
		}
	}
	e.mu.Unlock()
	if !nonZero {
		t.Fatal("expected non-zero filter state after processing")
	}

	if err := e.SetPosition(0); err != nil {
		t.Fatalf("SetPosition err: %v", err)
	}
	e.mu.Lock()
	for c := range e.proc.filters {
		for b := range e.proc.filters[c] {
			f := &e.proc.filters[c][b]
			if f.z1 != 0 || f.z2 != 0 {
				e.mu.Unlock()
				t.Fatalf("filter state not reset at channel %d band %d: z1=%v z2=%v", c, b, f.z1, f.z2)
			}
		}
	}
	e.mu.Unlock()
	if d.pos != 0 {
		t.Fatalf("underlying SetPosition not called: pos=%d", d.pos)
	}
}

// TestEQSettingsNormalize 收敛越界与 NaN。
func TestEQSettingsNormalize(t *testing.T) {
	s := EQSettings{Preamp: 100, Gains: [EQBands]float64{99, -99, math.NaN(), 3, 0, 0, 0, 0, 0, 0}}
	n := s.normalized()
	if n.Preamp != eqMaxPreampDB {
		t.Errorf("preamp = %v, want %v", n.Preamp, eqMaxPreampDB)
	}
	if n.Gains[0] != eqMaxGainDB || n.Gains[1] != eqMinGainDB {
		t.Errorf("gains not clamped: %v %v", n.Gains[0], n.Gains[1])
	}
	if n.Gains[2] != 0 {
		t.Errorf("NaN gain should be 0, got %v", n.Gains[2])
	}
}

// TestEQActive 直通判定。
func TestEQActive(t *testing.T) {
	zero := EQSettings{Enabled: true}
	if zero.active() {
		t.Error("flat enabled EQ should be inactive")
	}
	if (EQSettings{Enabled: false, Gains: [EQBands]float64{6}}).active() {
		t.Error("disabled EQ should be inactive")
	}
	if (EQSettings{Enabled: true, Bypass: true, Gains: [EQBands]float64{6}}).active() {
		t.Error("bypassed EQ should be inactive")
	}
	if !(EQSettings{Enabled: true, Gains: [EQBands]float64{6}}).active() {
		t.Error("boosted enabled EQ should be active")
	}
	if !(EQSettings{Enabled: true, Preamp: 3}).active() {
		t.Error("preamp-only EQ should be active")
	}
}
