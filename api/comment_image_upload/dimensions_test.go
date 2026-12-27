package comment_image_upload

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestDimensionsPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 31, 17))
	img.Set(0, 0, color.RGBA{G: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	width, height, ok := Dimensions(buf.Bytes())
	if !ok || width != 31 || height != 17 {
		t.Fatalf("dimensions=%dx%d ok=%v", width, height, ok)
	}
}

func webpChunk(kind string, payload []byte) []byte {
	out := make([]byte, 12, 12+8+len(payload))
	copy(out[0:4], "RIFF")
	copy(out[8:12], "WEBP")
	out = append(out, kind...)
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(payload)))
	out = append(out, size[:]...)
	out = append(out, payload...)
	return out
}

func TestDimensionsWebP(t *testing.T) {
	vp8 := make([]byte, 10)
	vp8[3], vp8[4], vp8[5] = 0x9d, 0x01, 0x2a
	binary.LittleEndian.PutUint16(vp8[6:8], 24)
	binary.LittleEndian.PutUint16(vp8[8:10], 12)
	vp8l := make([]byte, 5)
	vp8l[0] = 0x2f
	bits := uint32(23) | uint32(11)<<14
	binary.LittleEndian.PutUint32(vp8l[1:5], bits)
	vp8x := make([]byte, 10)
	vp8x[4], vp8x[5], vp8x[6] = 29, 0, 0 // width-1 = 29
	vp8x[7], vp8x[8], vp8x[9] = 14, 0, 0 // height-1 = 14
	for _, tc := range []struct {
		name   string
		data   []byte
		width  uint32
		height uint32
	}{
		{"VP8", webpChunk("VP8 ", vp8), 24, 12},
		{"VP8L", webpChunk("VP8L", vp8l), 24, 12},
		{"VP8X", webpChunk("VP8X", vp8x), 30, 15},
	} {
		width, height, ok := Dimensions(tc.data)
		if !ok || width != tc.width || height != tc.height {
			t.Fatalf("%s dimensions=%dx%d ok=%v", tc.name, width, height, ok)
		}
	}
	if _, _, ok := Dimensions(webpChunk("VP8 ", []byte{1, 2, 3})); ok {
		t.Fatal("truncated VP8 should fail")
	}
}
