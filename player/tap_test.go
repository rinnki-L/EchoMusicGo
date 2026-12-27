package player

import (
	"io"
	"testing"
)

func TestGainDecoderMuteZerosOutput(t *testing.T) {
	data := []float32{0.3, -0.8, 0.5}
	d := &stubDecoder{data: append([]float32(nil), data...), rate: 44100, ch: 2}
	g := newGainDecoder(d, nil)
	g.setMute(true)
	buf := make([]float32, len(data))
	if _, err := g.Read(buf); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	for i, v := range buf {
		if v != 0 {
			t.Errorf("muted sample %d = %v, want 0", i, v)
		}
	}
	// 恢复后必须回到原始数据。
	d2 := &stubDecoder{data: append([]float32(nil), data...), rate: 44100, ch: 2}
	g2 := newGainDecoder(d2, nil)
	g2.setMute(false)
	out := make([]float32, len(data))
	if _, err := g2.Read(out); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	for i := range data {
		if out[i] != data[i] {
			t.Errorf("unmuted sample %d = %v, want %v", i, out[i], data[i])
		}
	}
}

func TestTapDecoderDeliversPCM(t *testing.T) {
	var got []float32
	var gotCh, gotRate int
	stop := SubscribePCM(func(samples []float32, channels, rate int) {
		got = append([]float32(nil), samples...)
		gotCh, gotRate = channels, rate
	})
	defer stop()

	d := &stubDecoder{data: []float32{0.1, 0.2, -0.3, -0.4}, rate: 48000, ch: 2}
	tap := newTapDecoder(d, nil)
	buf := make([]float32, 4)
	if _, err := tap.Read(buf); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if len(got) != 4 || gotCh != 2 || gotRate != 48000 {
		t.Fatalf("tap got len=%d ch=%d rate=%d", len(got), gotCh, gotRate)
	}
	for i := range buf {
		if got[i] != buf[i] {
			t.Errorf("tap sample %d = %v want %v", i, got[i], buf[i])
		}
	}
}

func TestSubscribePCMReplaceAndStop(t *testing.T) {
	var hits []int
	stop1 := SubscribePCM(func([]float32, int, int) { hits = append(hits, 1) })
	stop2 := SubscribePCM(func([]float32, int, int) { hits = append(hits, 2) })
	deliverPCM(nil, 2, 44100)
	stop1() // 旧订阅取消不能移除新订阅
	deliverPCM(nil, 2, 44100)
	stop2()
	deliverPCM(nil, 2, 44100)
	if len(hits) != 2 || hits[0] != 2 || hits[1] != 2 {
		t.Fatalf("hits=%v want [2 2]", hits)
	}
}

func TestPlayerSetOutputMute(t *testing.T) {
	p := New()
	p.SetVolume(0.7)
	p.SetOutputMute(true)
	if !p.OutputMuted() || p.Volume() != 0.7 {
		t.Fatalf("muted=%v volume=%v", p.OutputMuted(), p.Volume())
	}
	p.SetOutputMute(false)
	if p.OutputMuted() {
		t.Fatal("OutputMuted should be false after unmute")
	}
}
