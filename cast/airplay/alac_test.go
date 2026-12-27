package airplay

import (
	"encoding/binary"
	"math"
	"testing"
)

type alacBitReader struct {
	b   []byte
	pos int
}

func (r *alacBitReader) read(n int) uint32 {
	var v uint32
	for i := 0; i < n; i++ {
		bytePos := r.pos >> 3
		if bytePos >= len(r.b) {
			r.pos++
			v <<= 1
			continue
		}
		bit := (r.b[bytePos] >> uint(7-(r.pos&7))) & 1
		v = v<<1 | uint32(bit)
		r.pos++
	}
	return v
}

// decodeALACEscapeForTest parses the subset the Phase 1 encoder emits.
func decodeALACEscapeForTest(t *testing.T, packet []byte, channels int) []int16 {
	t.Helper()
	r := &alacBitReader{b: packet}
	tag := r.read(3)
	wantTag := uint32(0)
	if channels == 2 {
		wantTag = 1
	}
	if tag != wantTag {
		t.Fatalf("element tag=%d want %d", tag, wantTag)
	}
	if inst := r.read(4); inst != 0 {
		t.Fatalf("instance=%d", inst)
	}
	if res := r.read(12); res != 0 {
		t.Fatalf("reserved=%#x", res)
	}
	header := r.read(4)
	if header&1 == 0 {
		t.Fatal("expected escape/uncompressed frame")
	}
	frames := ALACFrameSize
	partial := header>>3 != 0
	if partial {
		frames = int(r.read(32))
	}
	out := make([]int16, frames*channels)
	for i := 0; i < frames; i++ {
		for ch := 0; ch < channels; ch++ {
			out[i*channels+ch] = int16(uint16(r.read(16)))
		}
	}
	if end := r.read(3); end != 7 {
		t.Fatalf("END tag=%d", end)
	}
	// The encoder pads to the next byte after END; the reader is allowed to
	// sit mid-byte until that padding.
	r.pos = (r.pos + 7) &^ 7
	if r.pos > len(packet)*8 {
		t.Fatalf("frame overruns packet: %d > %d", r.pos, len(packet)*8)
	}
	return out
}

func TestALACMagicCookie(t *testing.T) {
	e := NewALACEncoder()
	c := e.MagicCookie()
	if len(c) != 24 {
		t.Fatalf("cookie len=%d", len(c))
	}
	if binary.BigEndian.Uint32(c[0:4]) != 352 || c[4] != 0 || c[5] != 16 ||
		c[6] != 40 || c[7] != 10 || c[8] != 14 || c[9] != 2 {
		t.Fatalf("cookie header=%v", c[:10])
	}
	if binary.BigEndian.Uint16(c[10:12]) != 255 || binary.BigEndian.Uint32(c[20:24]) != 44100 {
		t.Fatalf("cookie tail=%v", c)
	}
}

func TestALACEncodeRoundTrip(t *testing.T) {
	e := NewALACEncoder()
	samples := make([]int16, ALACFrameSize*2)
	for i := range samples {
		samples[i] = int16((i*37)%65536 - 32768)
	}
	packet, err := e.Encode(samples)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if len(packet) == 0 || len(packet) > e.MaxPacketSize() {
		t.Fatalf("packet len=%d max=%d", len(packet), e.MaxPacketSize())
	}
	got := decodeALACEscapeForTest(t, packet, 2)
	if len(got) != len(samples) {
		t.Fatalf("decoded %d samples want %d", len(got), len(samples))
	}
	for i := range samples {
		if got[i] != samples[i] {
			t.Fatalf("sample[%d]=%d want %d", i, got[i], samples[i])
		}
	}
}

func TestALACEncodePartialFrame(t *testing.T) {
	e := NewALACEncoder()
	samples := make([]int16, 100*2)
	for i := range samples {
		samples[i] = int16(i - 100)
	}
	packet, err := e.Encode(samples)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	got := decodeALACEscapeForTest(t, packet, 2)
	if len(got) != len(samples) {
		t.Fatalf("decoded %d want %d", len(got), len(samples))
	}
	for i := range samples {
		if got[i] != samples[i] {
			t.Fatalf("partial sample[%d]=%d want %d", i, got[i], samples[i])
		}
	}
}

func TestALACEncodeMono(t *testing.T) {
	e, err := NewALACEncoderFor(44100, 1, 352)
	if err != nil {
		t.Fatal(err)
	}
	samples := make([]int16, 352)
	for i := range samples {
		samples[i] = int16(math.Sin(float64(i)/10) * 1000)
	}
	packet, err := e.Encode(samples)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeALACEscapeForTest(t, packet, 1)
	for i := range samples {
		if got[i] != samples[i] {
			t.Fatalf("mono sample[%d]=%d want %d", i, got[i], samples[i])
		}
	}
}

func TestALACEncodeRejectsBadInput(t *testing.T) {
	e := NewALACEncoder()
	if _, err := e.Encode(nil); err == nil {
		t.Fatal("empty input should error")
	}
	if _, err := e.Encode(make([]int16, 3)); err == nil {
		t.Fatal("odd sample count should error")
	}
	if _, err := e.Encode(make([]int16, (ALACFrameSize+1)*2)); err == nil {
		t.Fatal("oversize frame should error")
	}
}
