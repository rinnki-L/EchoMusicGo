package airplay

import (
	"math"
	"testing"
)

func TestPCMSourceMonoToStereo(t *testing.T) {
	s := NewPCMSource()
	in := []float32{0.5, -0.5, 0.25}
	s.Write(in, 1, 44100)
	buf := make([]int16, 6)
	n := s.ReadFrame(buf)
	if n != 6 {
		t.Fatalf("read %d samples want 6", n)
	}
	want := []int16{16384, 16384, -16384, -16384, 8192, 8192}
	for i := range want {
		if buf[i] != want[i] {
			t.Fatalf("sample %d=%d want %d", i, buf[i], want[i])
		}
	}
}

func TestPCMSourceResamples48k(t *testing.T) {
	s := NewPCMSource()
	const frames = 4800 // 100ms @48k
	in := make([]float32, frames*2)
	for i := 0; i < frames; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/48000))
		in[i*2], in[i*2+1] = v, v
	}
	s.Write(in, 2, 48000)
	got := s.BufferedFrames()
	if got < 4380 || got > 4420 {
		t.Fatalf("resampled frames=%d want ~4410", got)
	}
	buf := make([]int16, got*2)
	if n := s.ReadFrame(buf); n != len(buf) {
		t.Fatalf("read %d want %d", n, len(buf))
	}
}

func TestPCMSourceRingOverflowKeepsNewest(t *testing.T) {
	s := NewPCMSource()
	// 写 5 秒单声道，环形只能留 4 秒。
	frames := ALACSampleRate * 5
	in := make([]float32, frames)
	for i := range in {
		in[i] = float32(i) / float32(frames)
	}
	s.Write(in, 1, 44100)
	if got := s.BufferedFrames(); got != ALACSampleRate*pcmRingSeconds {
		t.Fatalf("buffered=%d want %d", got, ALACSampleRate*pcmRingSeconds)
	}
	// 最旧的值应已被丢弃（第一个样本接近 0.2 而不是 0）。
	buf := make([]int16, 2)
	s.ReadFrame(buf)
	if buf[0] < 6000 {
		t.Fatalf("oldest sample=%d, expected dropped head (~0.2 full scale)", buf[0])
	}
}

func TestPCMSourceClearAndInvalid(t *testing.T) {
	s := NewPCMSource()
	s.Write([]float32{0.1, 0.1}, 0, 44100)
	s.Write([]float32{0.1, 0.1}, 2, 0)
	if s.BufferedFrames() != 0 {
		t.Fatal("invalid writes should be ignored")
	}
	s.Write([]float32{0.1, 0.1}, 2, 44100)
	if s.BufferedFrames() != 1 {
		t.Fatalf("buffered=%d", s.BufferedFrames())
	}
	s.Clear()
	if s.BufferedFrames() != 0 {
		t.Fatal("Clear should empty ring")
	}
}

func TestFloatToInt16Clamp(t *testing.T) {
	if f32to16(2) != 32767 || f32to16(-2) != -32767 {
		t.Fatalf("clamp=%d/%d", f32to16(2), f32to16(-2))
	}
}
