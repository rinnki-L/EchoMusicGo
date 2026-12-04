package player

// 合成 PCM 钉住分析：正弦钉频段/RMS/峰值/相关度，静音钉零与无响度，
// 节拍钉 BPM，色度钉调性，另验 SetAnalyzing 开关与「暂停不喂数据即定格」。

import (
	"io"
	"math"
	"testing"
)

// synth 生成 n 帧立体声（l=r）正弦，返回交错样本。
func synth(rate, n int, freq, amp float64) []float32 {
	out := make([]float32, n*2)
	for i := 0; i < n; i++ {
		v := float32(amp * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
		out[2*i], out[2*i+1] = v, v
	}
	return out
}

// feedChunks 把交错样本按 fftSize 分块直接喂 analyze（等价于解码出口）。
func feedChunks(an *analyzer, stereo []float32) int64 {
	n := 0
	var chunk int64
	l := make([]float32, fftSize)
	r := make([]float32, fftSize)
	for i := 0; i+2 <= len(stereo); i += 2 {
		l[n], r[n] = stereo[i], stereo[i+1]
		n++
		if n == fftSize {
			an.analyze(chunk, l, r, &anWindow)
			chunk++
			n = 0
		}
	}
	return chunk - 1 // 最后一个分块号
}

func bandOf(freq float64, rate int) int {
	// 复刻 analyzer 的 edges（含逐段至少 +1 的钳制，低频多个段落在同一 bin）。
	var edges [AnBands + 1]int
	lo, hi := math.Log(30), math.Log(16000)
	for i := range edges {
		f := math.Exp(lo + (hi-lo)*float64(i)/AnBands)
		edges[i] = max(1, min(fftSize/2-1, int(f*fftSize/float64(rate))))
	}
	for i := 1; i < len(edges); i++ {
		edges[i] = max(edges[i], edges[i-1]+1)
	}
	bin := int(freq * float64(fftSize) / float64(rate))
	for b := 0; b < AnBands; b++ {
		if bin >= edges[b] && bin < edges[b+1] {
			return b
		}
	}
	return 0
}

func TestAnalyzerSine(t *testing.T) {
	const rate = 48000
	an := newAnalyzer(rate)
	st := synth(rate, fftSize*8, 1000, 0.5)
	last := feedChunks(an, st)
	a, ok := an.at(last)
	if !ok {
		t.Fatal("分块未测到")
	}
	b := bandOf(1000, rate)
	if a.L[b] < 0.4 {
		t.Fatalf("1kHz 所在频段 %d 电平 %.3f 过低", b, a.L[b])
	}
	if math.Abs(float64(a.RmsL)-0.5/math.Sqrt2) > 0.02 {
		t.Fatalf("RMS %.3f，期望约 %.3f", a.RmsL, 0.5/math.Sqrt2)
	}
	if a.Peak < 0.45 {
		t.Fatalf("峰值 %.3f 过低", a.Peak)
	}
	if a.Corr < 0.99 {
		t.Fatalf("单声道相关度 %.3f，期望约 1", a.Corr)
	}
}

func TestAnalyzerIntegratedLoudness(t *testing.T) {
	const rate = 48000
	an := newAnalyzer(rate)
	// 2 秒 1 kHz 正弦，积分响度应可测；加倍振幅应约 +6 LU。
	an2 := newAnalyzer(rate)
	feedChunks(an, synth(rate, rate*2, 1000, 0.25))
	feedChunks(an2, synth(rate, rate*2, 1000, 0.5))
	lufs, gain, ok := an.integratedLoudness()
	if !ok {
		t.Fatal("2 秒正弦应可测积分响度")
	}
	if lufs < -40 || lufs > 0 {
		t.Fatalf("LUFS %.1f 超出合理范围", lufs)
	}
	if math.Abs(gain-(loudRef-lufs)) > 1e-9 {
		t.Fatalf("增益 %.2f 与参考 %.2f 不符", gain, loudRef-lufs)
	}
	loud2, _, ok2 := an2.integratedLoudness()
	if !ok2 {
		t.Fatal("加倍振幅应可测积分响度")
	}
	if d := loud2 - lufs; math.Abs(d-6.02) > 0.5 {
		t.Fatalf("振幅加倍后响度差 %.2f LU，期望约 6", d)
	}
	// 静音没有积分响度。
	sil := newAnalyzer(rate)
	feedChunks(sil, make([]float32, rate*2*2))
	if _, _, ok := sil.integratedLoudness(); ok {
		t.Fatal("静音不应有积分响度")
	}
}

func TestAnalyzerSilence(t *testing.T) {
	const rate = 48000
	an := newAnalyzer(rate)
	sil := make([]float32, fftSize*6*2)
	last := feedChunks(an, sil)
	a, ok := an.at(last)
	if !ok {
		t.Fatal("静音分块未测到")
	}
	if a.Peak != 0 || a.RmsL != 0 || a.RmsR != 0 || a.Low != 0 {
		t.Fatalf("静音应为零：%+v", a)
	}
	for _, v := range a.L {
		if v != 0 {
			t.Fatalf("静音频段应为 0，得 %v", a.L)
		}
	}
	if _, ok := an.loudness(last, 4); !ok {
		// 静音时 loudness 仍应有值（0），只是换算成 -70 LUFS。
		t.Fatal("静音分块的响度应可读（0）")
	}
}

func TestTempoOfBeat(t *testing.T) {
	const rate = 48000
	per := float64(rate) / fftSize // 每秒分块数
	n := int(per * 6)              // 6 秒
	lows := make([]float32, n)
	for i := range lows {
		lows[i] = 0.15
	}
	// 120 BPM：每 0.5 秒一个低频尖峰。
	for beat := 0; ; beat++ {
		at := int(float64(beat) * 0.5 * per)
		if at >= n {
			break
		}
		lows[at] = 0.95
	}
	bpm, ok := TempoOf(lows, per)
	if !ok {
		t.Fatal("应能测出 BPM")
	}
	if math.Abs(float64(bpm)-120) > 6 {
		t.Fatalf("BPM 测得 %.1f，期望约 120", bpm)
	}
	// 无起伏（恒定）时没有节拍。
	flat := make([]float32, n)
	for i := range flat {
		flat[i] = 0.3
	}
	if _, ok := TempoOf(flat, per); ok {
		t.Fatal("恒定低频不应有 BPM")
	}
}

func TestLoudMeter(t *testing.T) {
	const rate = 48000
	m := newLoudMeter(rate, 2)
	m.feed(synth(rate, rate*2, 1000, 0.5)) // 2 秒
	lufs, ok := m.integrated()
	if !ok {
		t.Fatal("2 秒正弦应可测积分响度")
	}
	if lufs < -40 || lufs > 0 {
		t.Fatalf("LUFS %.1f 超出合理范围", lufs)
	}
	sil := newLoudMeter(rate, 2)
	sil.feed(make([]float32, rate*2*2))
	if _, ok := sil.integrated(); ok {
		t.Fatal("静音不应有积分响度")
	}
}

func TestKeyOf(t *testing.T) {
	// C 大调音阶各音（C D E F G A B = 0 2 4 5 7 9 11）能量高。
	var ch [12]float32
	for _, i := range []int{0, 2, 4, 5, 7, 9, 11} {
		ch[i] = 1
	}
	name, sure := KeyOf(ch)
	if name != "C 大调" {
		t.Fatalf("测得调性 %q，期望 C 大调", name)
	}
	if sure <= 0 {
		t.Fatalf("把握应 > 0，得 %.3f", sure)
	}
}

// fakeDecoder 生成稳定的 440 Hz 立体声，用于测 tapDecoder 的开关与定格。
type fakeDecoder struct {
	rate, ch int
	n        int
	pos      int
}

func (d *fakeDecoder) SampleRate() int { return d.rate }
func (d *fakeDecoder) Channels() int   { return d.ch }
func (d *fakeDecoder) Len() int64      { return int64(d.n) }
func (d *fakeDecoder) SetPosition(frame int64) error {
	d.pos = int(frame)
	return nil
}
func (d *fakeDecoder) Read(buf []float32) (int, error) {
	frames := len(buf) / d.ch
	if d.pos >= d.n {
		return 0, io.EOF
	}
	if d.pos+frames > d.n {
		frames = d.n - d.pos
	}
	for i := 0; i < frames; i++ {
		v := float32(0.4 * math.Sin(2*math.Pi*440*float64(d.pos+i)/float64(d.rate)))
		buf[i*d.ch] = v
		if d.ch >= 2 {
			buf[i*d.ch+1] = v
		}
	}
	d.pos += frames
	return frames * d.ch, nil
}

func TestTapAnalyzingToggle(t *testing.T) {
	SetAnalyzing(false)
	d := &fakeDecoder{rate: 48000, ch: 2, n: 48000}
	tap := newTapDecoder(d, nil)
	buf := make([]float32, fftSize*2)
	for i := 0; i < 8; i++ {
		if _, err := tap.Read(buf); err != nil && err != io.EOF {
			t.Fatal(err)
		}
	}
	if tap.currentAnalyzer() != nil {
		t.Fatal("未开启分析时不应建分析器")
	}
	SetAnalyzing(true)
	defer SetAnalyzing(false)
	for i := 0; i < 8; i++ {
		if _, err := tap.Read(buf); err != nil && err != io.EOF {
			t.Fatal(err)
		}
	}
	an := tap.currentAnalyzer()
	if an == nil {
		t.Fatal("开启分析后应有分析器")
	}
	// 定格：同分块重复读一致；未测分块返回 false。
	first, ok := an.at(0)
	if !ok {
		t.Fatal("第 0 分块应已测到")
	}
	again, _ := an.at(0)
	if first.RmsL != again.RmsL || first.Peak != again.Peak {
		t.Fatal("暂停（不喂数据）应定格：同分块读数应一致")
	}
	if _, ok := an.at(9999); ok {
		t.Fatal("未测分块不应返回结果")
	}
}
