package player

import (
	"context"
	"math"
	"testing"
	"time"
)

// 等功率曲线的关键点：(0,0)、(0.5,sin(π/4)=√2/2)、(1,1)；线性曲线是 t。
func TestFadeGainCurves(t *testing.T) {
	cases := []struct {
		name  string
		curve FadeCurve
		t     float64
		want  float64
	}{
		{"eq-0", FadeEqualPower, 0, 0},
		{"eq-half", FadeEqualPower, 0.5, math.Sqrt2 / 2},
		{"eq-1", FadeEqualPower, 1, 1},
		{"eq-clamp-low", FadeEqualPower, -0.3, 0},
		{"eq-clamp-high", FadeEqualPower, 1.7, 1},
		{"lin-0", FadeLinear, 0, 0},
		{"lin-half", FadeLinear, 0.5, 0.5},
		{"lin-1", FadeLinear, 1, 1},
		{"lin-clamp", FadeLinear, 2, 1},
	}
	for _, c := range cases {
		if got := fadeGain(c.curve, c.t); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: fadeGain(%d,%v)=%v want %v", c.name, c.curve, c.t, got, c.want)
		}
	}
}

// 淡出是淡入的镜像：fadeOutGain(t) = fadeGain(1-t)。
func TestFadeOutInverse(t *testing.T) {
	for _, curve := range []FadeCurve{FadeEqualPower, FadeLinear} {
		for _, tt := range []float64{0, 0.25, 0.5, 0.75, 1} {
			got := fadeOutGain(curve, tt)
			want := fadeGain(curve, 1-tt)
			if math.Abs(got-want) > 1e-9 {
				t.Errorf("curve %d t=%v fadeOut=%v want %v", curve, tt, got, want)
			}
		}
	}
	// 端点：淡出从 1 到 0。
	if fadeOutGain(FadeLinear, 0) != 1 || fadeOutGain(FadeLinear, 1) != 0 {
		t.Fatalf("linear fade-out endpoints wrong: %v %v", fadeOutGain(FadeLinear, 0), fadeOutGain(FadeLinear, 1))
	}
}

// 等功率曲线的中点功率：sin²+cos²=1，验证两轨交叉时总功率恒定。
func TestEqualPowerConstantEnergy(t *testing.T) {
	for _, tt := range []float64{0.1, 0.3, 0.5, 0.7, 0.9} {
		in := fadeGain(FadeEqualPower, tt)
		out := fadeOutGain(FadeEqualPower, tt)
		if energy := in*in + out*out; math.Abs(energy-1) > 1e-9 {
			t.Errorf("t=%v energy=%v want 1", tt, energy)
		}
	}
}

func TestCrossfadeSettingsNormalized(t *testing.T) {
	cases := []struct {
		in   CrossfadeSettings
		want CrossfadeSettings
	}{
		// 未开启：不动时长（0 保持 0），曲线归到等功率。
		{CrossfadeSettings{Enabled: false, Duration: 0, Curve: FadeLinear}, CrossfadeSettings{Enabled: false, Duration: 0, Curve: FadeLinear}},
		// 开启且显式时长 0：保留 0（不做淡变），不再补默认值。
		{CrossfadeSettings{Enabled: true, Duration: 0, Curve: FadeEqualPower}, CrossfadeSettings{Enabled: true, Duration: 0, Curve: FadeEqualPower}},
		// 超上限：钳到 12s。
		{CrossfadeSettings{Enabled: true, Duration: time.Minute, Curve: FadeLinear}, CrossfadeSettings{Enabled: true, Duration: maxFadeDuration, Curve: FadeLinear}},
		// 负时长：钳到 0；未知曲线归等功率。
		{CrossfadeSettings{Enabled: false, Duration: -time.Second, Curve: FadeCurve(9)}, CrossfadeSettings{Enabled: false, Duration: 0, Curve: FadeEqualPower}},
		// 正常值原样。
		{CrossfadeSettings{Enabled: true, Duration: 3 * time.Second, Curve: FadeLinear}, CrossfadeSettings{Enabled: true, Duration: 3 * time.Second, Curve: FadeLinear}},
	}
	for i, c := range cases {
		if got := c.in.normalized(); got != c.want {
			t.Errorf("case %d: normalized(%+v)=%+v want %+v", i, c.in, got, c.want)
		}
	}
}

// SetCrossfade 记忆完整设置，关闭时把音量恢复到设定值（不留在淡变中间态）。
func TestSetCrossfadeRoundTrip(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	srv, _ := newRangeServer(t, wavBytes(4000))
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/song"}); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer p.Close()

	p.SetVolume(0.5)
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 3 * time.Second, Curve: FadeLinear})
	if got := p.Crossfade(); got != (CrossfadeSettings{Enabled: true, Duration: 3 * time.Second, Curve: FadeLinear}) {
		t.Fatalf("Crossfade()=%+v", got)
	}
	if !p.fade {
		t.Fatal("Enabled 应同步到 fade 开关")
	}
	p.SetCrossfade(CrossfadeSettings{Enabled: false, Duration: 3 * time.Second, Curve: FadeEqualPower})
	if v := p.Volume(); v != 0.5 {
		t.Fatalf("关闭淡变后 Volume=%v want 0.5", v)
	}
}

// 淡变开启时 Play 最终把有效音量落到设定值（曲线末点=1）。
func TestFadeInReachesTarget(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	srv, _ := newRangeServer(t, wavBytes(4000))
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/song"}); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer p.Close()
	p.SetVolume(0.4)
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 120 * time.Millisecond, Curve: FadeEqualPower})
	p.Play()
	if !p.Playing() {
		t.Fatal("Play 应生效")
	}
	// 等淡变走完（dur + 余量）。
	time.Sleep(200 * time.Millisecond)
	p.mu.Lock()
	inner := p.inner
	p.mu.Unlock()
	if inner == nil {
		t.Fatal("应有音源")
	}
	if v := inner.Volume(); math.Abs(v-0.4) > 1e-6 {
		t.Fatalf("淡入结束后原生音量=%v want 0.4", v)
	}
}

// 显式 0 秒淡变是合法设置：SetCrossfade 必须原样记忆，不能被补成默认 2s。
func TestSetCrossfadeExplicitZeroDuration(t *testing.T) {
	p := New()
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 0, Curve: FadeLinear})
	got := p.Crossfade()
	if got != (CrossfadeSettings{Enabled: true, Duration: 0, Curve: FadeLinear}) {
		t.Fatalf("Crossfade()=%+v want enabled with 0ms", got)
	}
}

// 暂停淡出期间改音量/淡变设置不能取消暂停意图：SetVolume 会让淡变代数失效，
// 但 goroutine 仍必须在结束时调用 inner.Pause()。
func TestPauseFadeSurvivesSetVolume(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	srv, _ := newRangeServer(t, wavBytes(160000)) // 约 10s@8k
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/song"}); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer p.Close()
	p.SetVolume(0.5)
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 600 * time.Millisecond, Curve: FadeLinear})
	p.Play()
	if !p.Playing() {
		t.Fatal("Play 应生效")
	}
	p.Pause()
	// 淡出进行中连续改音量（会 fadeGen++，旧实现因此不执行 Pause）。
	p.SetVolume(0.8)
	p.SetVolume(0.3)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !p.Playing() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("暂停淡出被 SetVolume 打断，播放器仍在播放")
}

// N3：暂停淡出中关闭淡变再 Play，快速路径必须清 pausePending，否则旧的
// 暂停 goroutine 会在 Play 之后又把播放器暂停。
func TestPlayFastPathCancelsPendingPause(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	srv, _ := newRangeServer(t, wavBytes(160000))
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/song"}); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer p.Close()
	p.SetVolume(0.5)
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 600 * time.Millisecond, Curve: FadeLinear})
	p.Play()
	if !p.Playing() {
		t.Fatal("首次 Play 应生效")
	}
	p.Pause()        // 进入暂停淡出
	p.SetFade(false) // 关闭淡变，Pause goroutine 仍在
	p.Play()         // 快速路径：必须取消 pausePending 并取消在途淡出
	time.Sleep(800 * time.Millisecond)
	if !p.Playing() {
		t.Fatal("快速路径 Play 后仍被旧暂停 goroutine 暂停")
	}
}
