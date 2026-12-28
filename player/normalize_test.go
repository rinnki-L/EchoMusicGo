package player

import (
	"math"
	"testing"
)

func TestComputeNormalizationGain(t *testing.T) {
	cases := []struct {
		name   string
		lufs   float64
		target float64
		maxDB  float64
		want   float64
	}{
		// 曲目比目标响 8 dB，衰减 8 dB。
		{"attenuate", -10, -18, 12, math.Pow(10, -8.0/20)},
		// 曲目比目标轻 6 dB，抬升 6 dB。
		{"boost", -24, -18, 12, math.Pow(10, 6.0/20)},
		// 需要抬升 30 dB，被 maxGainDB=12 钳住。
		{"boost-clamp", -48, -18, 12, math.Pow(10, 12.0/20)},
		// 需要衰减 30 dB，被对称钳到 -12。
		{"attenuate-clamp", 12, -18, 12, math.Pow(10, -12.0/20)},
		// 近静音不做归一。
		{"silence", -70, -18, 12, 1},
		{"silence-below", -90, -18, 12, 1},
		// NaN 不归一。
		{"nan", math.NaN(), -18, 12, 1},
	}
	for _, c := range cases {
		got := computeNormalizationGain(c.lufs, c.target, c.maxDB)
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestNormalizationSettingsNormalized(t *testing.T) {
	cases := []struct {
		in   NormalizationSettings
		want NormalizationSettings
	}{
		// 零值走默认基准与上限（Enabled 保持 false）。
		{NormalizationSettings{}, NormalizationSettings{Enabled: false, TargetLUFS: defaultNormalizeTarget, MaxGainDB: defaultNormalizeMaxGain}},
		// 目标越界钳制。
		{NormalizationSettings{Enabled: true, TargetLUFS: -100, MaxGainDB: 12}, NormalizationSettings{Enabled: true, TargetLUFS: minNormalizeTarget, MaxGainDB: 12}},
		{NormalizationSettings{Enabled: true, TargetLUFS: 0, MaxGainDB: 12}, NormalizationSettings{Enabled: true, TargetLUFS: defaultNormalizeTarget, MaxGainDB: 12}},
		// 最大增益越界钳制。
		{NormalizationSettings{Enabled: true, TargetLUFS: -20, MaxGainDB: 99}, NormalizationSettings{Enabled: true, TargetLUFS: -20, MaxGainDB: maxNormalizeMaxGainCap}},
		// 正常值原样。
		{NormalizationSettings{Enabled: true, TargetLUFS: -16, MaxGainDB: 6}, NormalizationSettings{Enabled: true, TargetLUFS: -16, MaxGainDB: 6}},
	}
	for i, c := range cases {
		if got := c.in.normalized(); got != c.want {
			t.Errorf("case %d: normalized(%+v)=%+v want %+v", i, c.in, got, c.want)
		}
	}
}

// 构造一段恒定振幅的正弦样本，用于检验归一化读取链（复用 eq_test 的 stubDecoder）。
func sineSamples(rate, frames int, amp float64) []float32 {
	out := make([]float32, frames)
	for i := range out {
		out[i] = float32(amp * math.Sin(2*math.Pi*1000*float64(i)/float64(rate)))
	}
	return out
}

// 关闭时归一化层完全直通。
func TestNormDecoderDisabledPassthrough(t *testing.T) {
	data := sineSamples(8000, 800, 0.5)
	d := &stubDecoder{data: data, rate: 8000, ch: 1}
	nd := newNormDecoder(d, NormalizationSettings{Enabled: false})
	buf := make([]float32, 800)
	n, _ := nd.Read(buf)
	for i := 0; i < n; i++ {
		if math.Abs(float64(buf[i]-data[i])) > 1e-6 {
			t.Fatalf("disabled 应直通，样本 %d = %v want %v", i, buf[i], data[i])
		}
	}
}

// 开启后积累约 3s 定出增益：0.5 正弦（约 -9.7 LUFS）拉到 -18 LUFS，
// 应是衰减（gain<1），且已 settled。
func TestNormDecoderSettlesAndAttenuates(t *testing.T) {
	data := sineSamples(8000, 4*8000, 0.5) // 4s
	d := &stubDecoder{data: data, rate: 8000, ch: 1}
	nd := newNormDecoder(d, NormalizationSettings{Enabled: true, TargetLUFS: -18, MaxGainDB: 12})
	buf := make([]float32, 800)
	for {
		n, err := nd.Read(buf)
		if n == 0 || err != nil {
			break
		}
	}
	nd.mu.Lock()
	settled := nd.settled
	gain := nd.gain
	nd.mu.Unlock()
	if !settled {
		t.Fatal("喂入 4s 后应已定出归一增益")
	}
	if !(gain > 0.2 && gain < 0.7) {
		t.Fatalf("0.5 正弦拉到 -18 LUFS 应明显衰减，实际 gain=%v", gain)
	}
}

// Player.SetNormalization 记忆并归一化设置，未打开音源也可读写。
func TestPlayerSetNormalizationRoundTrip(t *testing.T) {
	p := New()
	p.SetNormalization(NormalizationSettings{Enabled: true, TargetLUFS: -16, MaxGainDB: 8})
	got := p.Normalization()
	if !got.Enabled || got.TargetLUFS != -16 || got.MaxGainDB != 8 {
		t.Fatalf("Normalization()=%+v", got)
	}
	// 越界值被归一化。
	p.SetNormalization(NormalizationSettings{Enabled: true, TargetLUFS: 0, MaxGainDB: 0})
	got = p.Normalization()
	if got.TargetLUFS != defaultNormalizeTarget || got.MaxGainDB != defaultNormalizeMaxGain {
		t.Fatalf("越界值未归一化: %+v", got)
	}
}

// 定增益后不再喂响度计，长曲的 fed 不会无限增长。
func TestNormDecoderStopsFeedingAfterSettled(t *testing.T) {
	const rate = 8000
	data := sineSamples(rate, 8*rate, 0.5)
	d := &stubDecoder{data: data, rate: rate, ch: 1}
	nd := newNormDecoder(d, NormalizationSettings{Enabled: true, TargetLUFS: -18, MaxGainDB: 12})
	buf := make([]float32, 800)
	for {
		n, err := nd.Read(buf)
		if err != nil {
			break
		}
		if n == 0 {
			t.Fatal("Read 无进展")
		}
		nd.mu.Lock()
		settled := nd.settled
		fed := nd.fed
		nd.mu.Unlock()
		if settled {
			// 再喂 2 秒，fed 必须保持不变。
			for i := 0; i < 20; i++ {
				if _, err := nd.Read(buf); err != nil {
					break
				}
			}
			nd.mu.Lock()
			fedAfter := nd.fed
			nd.mu.Unlock()
			if fedAfter != fed {
				t.Fatalf("定增益后 fed 仍在增长: %d -> %d", fed, fedAfter)
			}
			return
		}
	}
	t.Fatal("4s 内未定出增益")
}
