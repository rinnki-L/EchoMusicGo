package player

import (
	"io"
	"math"
	"testing"
)

// splitVolume 把有效音量拆成原生音量与软件增益：100% 以下全走原生，超过后
// 原生封顶 1，超出部分交给软件增益。上限 150%。
func TestSplitVolume(t *testing.T) {
	cases := []struct {
		v             float64
		native, boost float64
	}{
		{0, 0, 1},
		{0.5, 0.5, 1},
		{1, 1, 1},
		{1.25, 1, 1.25},
		{1.5, 1, 1.5},
		{2.0, 1, maxVolumeBoost}, // 超上限收敛到 1.5
		{-0.3, 0, 1},             // 负值收敛到静音
	}
	for _, c := range cases {
		native, boost := splitVolume(c.v)
		if math.Abs(native-c.native) > 1e-9 || math.Abs(boost-c.boost) > 1e-9 {
			t.Errorf("splitVolume(%v) = (%v,%v)，想要 (%v,%v)", c.v, native, boost, c.native, c.boost)
		}
	}
}

// gainDecoder 在增益 <=1 时逐样本直通，不改变数据。
func TestGainDecoderPassthroughAtUnity(t *testing.T) {
	data := []float32{0.2, -0.7, 0.9, -0.95}
	d := &stubDecoder{data: append([]float32(nil), data...), rate: 48000, ch: 2}
	g := newGainDecoder(d, nil)
	g.setGain(1)
	buf := make([]float32, len(data))
	n, err := g.Read(buf)
	if err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if n != len(data) {
		t.Fatalf("读取 %d，想要 %d", n, len(data))
	}
	for i := range data {
		if buf[i] != data[i] {
			t.Errorf("直通第 %d 个样本变了：%v → %v", i, data[i], buf[i])
		}
	}
}

// gainDecoder 在增益 >1 时放大样本，并用软限幅把峰值压回 1 以内（防削波）。
func TestGainDecoderBoostSoftLimits(t *testing.T) {
	// 0.45 * 1.5 = 0.675 在阈值 0.9 以下，应线性放大、不触发限幅。
	data := []float32{0.45, -0.45}
	d := &stubDecoder{data: append([]float32(nil), data...), rate: 48000, ch: 2}
	g := newGainDecoder(d, nil)
	g.setGain(1.5)
	buf := make([]float32, len(data))
	if _, err := g.Read(buf); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	for i := range data {
		want := data[i] * 1.5
		if math.Abs(float64(buf[i]-want)) > 1e-6 {
			t.Errorf("样本 %d = %v，想要 %v", i, buf[i], want)
		}
	}

	// 0.9 * 1.5 = 1.35 超过阈值，软限幅后必须 <1.0 且符号保持。
	loud := &stubDecoder{data: []float32{0.9, -0.9}, rate: 48000, ch: 2}
	g2 := newGainDecoder(loud, nil)
	g2.setGain(1.5)
	out := make([]float32, 2)
	if _, err := g2.Read(out); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if out[0] <= 0.9 || out[0] >= 1.0 {
		t.Errorf("正峰软限幅后应落在 (0.9,1)，实际 %v", out[0])
	}
	if out[1] >= -0.9 || out[1] <= -1.0 {
		t.Errorf("负峰软限幅后应落在 (-1,-0.9)，实际 %v", out[1])
	}
}

// SetVolume 记住 >100% 的有效音量（150% 上限），并收敛越界值。
func TestPlayerSetVolumeBoostClamps(t *testing.T) {
	p := New()
	p.SetVolume(1.25)
	if v := p.Volume(); math.Abs(v-1.25) > 1e-9 {
		t.Fatalf("Volume = %v，想要 1.25", v)
	}
	p.SetVolume(3)
	if v := p.Volume(); math.Abs(v-maxVolumeBoost) > 1e-9 {
		t.Fatalf("Volume = %v，上限应收敛到 %v", v, maxVolumeBoost)
	}
	p.SetVolume(-1)
	if v := p.Volume(); v != 0 {
		t.Fatalf("负音量应收敛到 0，实际 %v", v)
	}
}
