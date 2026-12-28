package player

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// directConv 是朴素时域卷积，作为频域分块卷积的参照真值。
func directConv(sig, ir []float32) []float32 {
	out := make([]float32, len(sig)+len(ir)-1)
	for n := range out {
		var s float64
		for k := 0; k < len(ir); k++ {
			j := n - k
			if j >= 0 && j < len(sig) {
				s += float64(sig[j]) * float64(ir[k])
			}
		}
		out[n] = float32(s)
	}
	return out
}

// 分块频域卷积（含跨分区、跨块）必须与朴素时域卷积一致。
func TestConvoyBlockMatchesDirect(t *testing.T) {
	cases := []struct {
		name string
		n, m int
	}{
		{"short-ir", 3000, 100},
		{"one-block-ir", 2000, 1024},
		{"two-partition-ir", 5000, 1500}, // IR 跨 2 个分区
		{"short-signal", 300, 400},       // 信号短于一块
	}
	for _, c := range cases {
		sig := make([]float32, c.n)
		ir := make([]float32, c.m)
		for i := range sig {
			sig[i] = float32(0.3 * math.Sin(float64(i)*0.05))
		}
		for i := range ir {
			ir[i] = float32(0.1 * math.Exp(-float64(i)/float64(c.m)) * math.Cos(float64(i)*0.3))
		}
		got := convoyBlock(sig, ir)
		want := directConv(sig, ir)
		if len(got) != len(want) {
			t.Fatalf("%s: len(got)=%d want %d", c.name, len(got), len(want))
		}
		var maxErr float64
		for i := range want {
			if d := math.Abs(float64(got[i] - want[i])); d > maxErr {
				maxErr = d
			}
		}
		if maxErr > 1e-3 {
			t.Fatalf("%s: 最大误差 %v 过大", c.name, maxErr)
		}
	}
}

// 单位脉冲 IR（[1]）在 mix=1 时应复现原信号。
func TestConvolverIdentityImpulse(t *testing.T) {
	cv := newConvolver([]float32{1})
	sig := make([]float32, convBlock)
	for i := range sig {
		sig[i] = float32(0.5 * math.Sin(float64(i)*0.1))
	}
	out := cv.process(sig, 1)
	var maxErr float64
	for i := range sig {
		if d := math.Abs(float64(out[i] - sig[i])); d > maxErr {
			maxErr = d
		}
	}
	if maxErr > 1e-6 {
		t.Fatalf("单位脉冲卷积未复现信号，最大误差 %v", maxErr)
	}
}

// 干湿混合：mix=0 时输出应等于干声（直通）。
func TestConvolverMixZeroIsDry(t *testing.T) {
	// 用非单位 IR，但 mix=0 → 只出干声。
	cv := newConvolver([]float32{0.5, 0.25, 0.1})
	sig := make([]float32, convBlock)
	for i := range sig {
		sig[i] = float32(math.Sin(float64(i) * 0.07))
	}
	out := cv.process(sig, 0)
	for i := range sig {
		if math.Abs(float64(out[i]-sig[i])) > 1e-6 {
			t.Fatalf("mix=0 应为干声，样本 %d = %v want %v", i, out[i], sig[i])
		}
	}
}

// 解析 16-bit 单声道 WAV：样本数与采样率正确，下混/幅值在合理范围。
func TestParseImpulseResponseWAV(t *testing.T) {
	frames := 256
	data := wavBytes(frames) // 8kHz 单声道 16-bit
	ir, err := ParseImpulseResponse(data)
	if err != nil {
		t.Fatalf("ParseImpulseResponse: %v", err)
	}
	if ir.SampleRate != 8000 {
		t.Fatalf("SampleRate=%d want 8000", ir.SampleRate)
	}
	if ir.Frames != frames {
		t.Fatalf("Frames=%d want %d", ir.Frames, frames)
	}
	if len(ir.Samples) != frames {
		t.Fatalf("len(Samples)=%d want %d", len(ir.Samples), frames)
	}
}

// 非 WAV 数据显式报不支持（不 panic、不静默成功）。
func TestParseImpulseResponseRejectsNonWAV(t *testing.T) {
	if _, err := ParseImpulseResponse([]byte("not a wav file at all")); err == nil {
		t.Fatal("非 WAV 应返回错误")
	}
}

// 关闭时 impulseDecoder 完全直通。
func TestImpulseDecoderPassthroughWhenDisabled(t *testing.T) {
	data := []float32{0.1, -0.2, 0.3, -0.4}
	d := &stubDecoder{data: data, rate: 8000, ch: 1}
	id := newImpulseDecoder(d, &ImpulseResponse{Samples: []float32{1}}, false, 1)
	buf := make([]float32, len(data))
	n, _ := id.Read(buf)
	for i := 0; i < n; i++ {
		if buf[i] != data[i] {
			t.Fatalf("关闭时应直通，样本 %d=%v want %v", i, buf[i], data[i])
		}
	}
}

// 开启时单位脉冲 IR：输出前缀应复现输入（逐块缓冲，忽略尾部补零）。
func TestImpulseDecoderIdentity(t *testing.T) {
	frames := convBlock*2 + 100
	data := make([]float32, frames)
	for i := range data {
		data[i] = float32(0.4 * math.Sin(float64(i)*0.02))
	}
	d := &stubDecoder{data: data, rate: 8000, ch: 1}
	id := newImpulseDecoder(d, &ImpulseResponse{Samples: []float32{1}}, true, 1)
	var got []float32
	buf := make([]float32, 500)
	for {
		n, err := id.Read(buf)
		if n > 0 {
			got = append(got, buf[:n]...)
		}
		if err != nil {
			break
		}
	}
	if len(got) < frames {
		t.Fatalf("输出样本数 %d < 输入 %d", len(got), frames)
	}
	var maxErr float64
	for i := 0; i < frames; i++ {
		if d := math.Abs(float64(got[i] - data[i])); d > maxErr {
			maxErr = d
		}
	}
	if maxErr > 1e-5 {
		t.Fatalf("单位脉冲 IR 未复现输入，最大误差 %v", maxErr)
	}
}

// seek 后必须清空分块输入与卷积输出，避免旧位置残响串到新位置。
func TestImpulseDecoderSetPositionClearsBuffers(t *testing.T) {
	d := &stubDecoder{data: make([]float32, 4096), rate: 8000, ch: 1}
	id := newImpulseDecoder(d, &ImpulseResponse{Samples: []float32{1}, SampleRate: 8000, Frames: 1}, true, 1)
	buf := make([]float32, 512)
	if n, err := id.Read(buf); n == 0 || err != nil {
		t.Fatalf("Read: n=%d err=%v", n, err)
	}
	if len(id.outFIFO) == 0 {
		t.Fatal("一次 Read 后应有未输出的卷积缓冲")
	}
	if err := id.SetPosition(1000); err != nil {
		t.Fatalf("SetPosition: %v", err)
	}
	if d.pos != 1000 {
		t.Fatalf("底层 SetPosition 未生效: pos=%d", d.pos)
	}
	if len(id.inFrames) != 0 || len(id.outFIFO) != 0 {
		t.Fatalf("seek 后缓冲未清空: in=%d out=%d", len(id.inFrames), len(id.outFIFO))
	}
}

// Player.LoadImpulse 从本地文件读取并启用；SetImpulseEnabled(false) 关闭。
func TestPlayerLoadImpulse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ir.wav")
	if err := os.WriteFile(path, wavBytes(128), 0o600); err != nil {
		t.Fatalf("写 IR: %v", err)
	}
	p := New()
	if err := p.LoadImpulse(path, 0.8); err != nil {
		t.Fatalf("LoadImpulse: %v", err)
	}
	if !p.ImpulseEnabled() {
		t.Fatal("加载后应启用卷积")
	}
	p.SetImpulseEnabled(false)
	if p.ImpulseEnabled() {
		t.Fatal("SetImpulseEnabled(false) 后不应启用")
	}
}

// buildStereoWAV 造一段 16-bit 立体声 WAV（供解析下混测试）。
func buildStereoWAV(rate int, left, right []int16) []byte {
	n := len(left)
	data := make([]byte, n*4)
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint16(data[i*4:], uint16(left[i]))
		binary.LittleEndian.PutUint16(data[i*4+2:], uint16(right[i]))
	}
	buf := make([]byte, 44+len(data))
	copy(buf, "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+len(data)))
	copy(buf[8:], "WAVE")
	copy(buf[12:], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:], 2) // stereo
	binary.LittleEndian.PutUint32(buf[24:], uint32(rate))
	binary.LittleEndian.PutUint32(buf[28:], uint32(rate*4))
	binary.LittleEndian.PutUint16(buf[32:], 4)
	binary.LittleEndian.PutUint16(buf[34:], 16)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(len(data)))
	copy(buf[44:], data)
	return buf
}

func TestParseImpulseStereoDownmix(t *testing.T) {
	left := []int16{1000, 2000, 3000}
	right := []int16{3000, 2000, 1000}
	ir, err := ParseImpulseResponse(buildStereoWAV(44100, left, right))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if ir.Frames != 3 {
		t.Fatalf("Frames=%d want 3", ir.Frames)
	}
	// 下混均值：(1000+3000)/2=2000 → 2000/32768。
	if want := float32(2000.0 / 32768); math.Abs(float64(ir.Samples[0]-want)) > 1e-4 {
		t.Fatalf("下混样本 %v want %v", ir.Samples[0], want)
	}
}

// 长 IR（跨多个分区）在解码器 EOF 后必须冲出全部混响尾，且长度与逐样本
// 都与朴素时域卷积一致。3000 样本 + 1500 抽头 IR 的期望长度是 4499。
func TestImpulseDecoderLongIRTailMatchesDirect(t *testing.T) {
	const sigLen, irLen = 3000, 1500
	sig := make([]float32, sigLen)
	ir := make([]float32, irLen)
	for i := range sig {
		sig[i] = float32(0.35 * math.Sin(float64(i)*0.037))
	}
	for i := range ir {
		ir[i] = float32(0.12 * math.Exp(-float64(i)/float64(irLen)) * math.Cos(float64(i)*0.21))
	}
	id := newImpulseDecoder(&stubDecoder{data: sig, rate: 8000, ch: 1},
		&ImpulseResponse{Samples: ir, SampleRate: 8000, Frames: irLen}, true, 1)
	var got []float32
	buf := make([]float32, 512)
	for {
		n, err := id.Read(buf)
		if n > 0 {
			got = append(got, buf[:n]...)
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("Read: %v", err)
		}
		if n == 0 {
			t.Fatal("Read 无进展（0, nil）")
		}
	}
	want := directConv(sig, ir)
	if len(got) != len(want) {
		t.Fatalf("输出长度 %d，期望 %d（尾部丢失 %d）", len(got), len(want), len(want)-len(got))
	}
	var maxErr float64
	for i := range want {
		if d := math.Abs(float64(got[i] - want[i])); d > maxErr {
			maxErr = d
		}
	}
	if maxErr > 1e-3 {
		t.Fatalf("长 IR 卷积最大误差 %v 过大", maxErr)
	}
}

// failingDecoder 在数据读完后返回指定错误（而非 io.EOF）。
type failingDecoder struct {
	*stubDecoder
	err error
}

func (d *failingDecoder) Read(buf []float32) (int, error) {
	n, err := d.stubDecoder.Read(buf)
	if err == io.EOF {
		return 0, d.err
	}
	return n, err
}

// 上游解码/网络错误必须原样返回，不能伪装成 EOF。
func TestImpulseDecoderPropagatesUpstreamError(t *testing.T) {
	boom := errors.New("boom")
	data := make([]float32, 500)
	for i := range data {
		data[i] = 0.1
	}
	d := &failingDecoder{stubDecoder: &stubDecoder{data: data, rate: 8000, ch: 1}, err: boom}
	id := newImpulseDecoder(d, &ImpulseResponse{Samples: []float32{1}, SampleRate: 8000, Frames: 1}, true, 1)
	buf := make([]float32, 256)
	var read int
	for {
		n, err := id.Read(buf)
		read += n
		if err != nil {
			if !errors.Is(err, boom) {
				t.Fatalf("Read err=%v，期望 boom", err)
			}
			break
		}
		if n == 0 {
			t.Fatal("Read 无进展（0, nil）")
		}
	}
	if read < len(data) {
		t.Fatalf("错误前应返回已解码样本，实际 %d < %d", read, len(data))
	}
}

// SetImpulseMix 仅更新干湿比，保留已加载 IR 与启用状态。
func TestPlayerSetImpulseMix(t *testing.T) {
	p := New()
	p.SetImpulse(&ImpulseResponse{Samples: []float32{1}, SampleRate: 8000, Frames: 1}, 0.2, true)
	p.SetImpulseMix(0.75)
	if !p.ImpulseEnabled() {
		t.Fatal("SetImpulseMix 不应关闭卷积")
	}
	p.mu.Lock()
	mix := p.impulseMix
	p.mu.Unlock()
	if mix != 0.75 {
		t.Fatalf("impulseMix=%v want 0.75", mix)
	}
}

// SetImpulseMix 与 SetImpulse 并发调用不应有数据竞争（-race 覆盖）。
func TestPlayerSetImpulseMixConcurrent(t *testing.T) {
	p := New()
	ir := &ImpulseResponse{Samples: []float32{1}, SampleRate: 8000, Frames: 1}
	p.SetImpulse(ir, 0.2, true)
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				p.SetImpulseMix(float64(i%10) / 10)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			p.SetImpulse(ir, 0.5, i%2 == 0)
		}
	}()
	wg.Wait()
}
