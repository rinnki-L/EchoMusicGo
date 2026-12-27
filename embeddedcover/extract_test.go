package embeddedcover

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// pngHeader 返回一段以 PNG 魔数开头的伪图片数据（长度可辨识）。
func pngBytes(n int) []byte {
	head := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	out := make([]byte, len(head)+n)
	copy(out, head)
	for i := 0; i < n; i++ {
		out[len(head)+i] = byte(i)
	}
	return out
}

func jpgBytes(n int) []byte {
	head := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0, 0, 0, 0, 0, 0, 0}
	out := make([]byte, len(head)+n)
	copy(out, head)
	return out
}

func syncsafeBytes(n int) []byte {
	return []byte{byte(n>>21) & 0x7F, byte(n>>14) & 0x7F, byte(n>>7) & 0x7F, byte(n) & 0x7F}
}

func apicFrame(picture []byte, ptype byte, mime string) []byte {
	body := []byte{0} // encoding latin1
	body = append(body, []byte(mime)...)
	body = append(body, 0)
	body = append(body, ptype)
	body = append(body, 0) // empty description
	body = append(body, picture...)
	frame := []byte("APIC")
	var sz [4]byte
	binary.BigEndian.PutUint32(sz[:], uint32(len(body)))
	frame = append(frame, sz[:]...)
	frame = append(frame, 0, 0) // flags
	frame = append(frame, body...)
	return frame
}

func buildID3v23(frames ...[]byte) []byte {
	var body []byte
	for _, f := range frames {
		body = append(body, f...)
	}
	tag := []byte("ID3")
	tag = append(tag, 0x03, 0x00, 0x00)
	tag = append(tag, syncsafeBytes(len(body))...)
	tag = append(tag, body...)
	return tag
}

func flacBlock(last bool, typ byte, payload []byte) []byte {
	h := typ
	if last {
		h |= 0x80
	}
	out := []byte{h, byte(len(payload) >> 16), byte(len(payload) >> 8), byte(len(payload))}
	return append(out, payload...)
}

func pictureBlock(ptype uint32, mime string, picture []byte) []byte {
	var b bytes.Buffer
	var u [4]byte
	binary.BigEndian.PutUint32(u[:], ptype)
	b.Write(u[:])
	binary.BigEndian.PutUint32(u[:], uint32(len(mime)))
	b.Write(u[:])
	b.WriteString(mime)
	binary.BigEndian.PutUint32(u[:], 0) // desc len
	b.Write(u[:])
	binary.BigEndian.PutUint32(u[:], 0) // width
	b.Write(u[:])
	binary.BigEndian.PutUint32(u[:], 0) // height
	b.Write(u[:])
	binary.BigEndian.PutUint32(u[:], 0) // depth
	b.Write(u[:])
	binary.BigEndian.PutUint32(u[:], 0) // colors
	b.Write(u[:])
	binary.BigEndian.PutUint32(u[:], uint32(len(picture)))
	b.Write(u[:])
	b.Write(picture)
	return b.Bytes()
}

func buildFLAC(pic []byte, ptype uint32) []byte {
	out := []byte("fLaC")
	out = append(out, flacBlock(true, 6, pictureBlock(ptype, "image/png", pic))...)
	return out
}

func TestExtFromBytes(t *testing.T) {
	cases := map[string]string{
		"png":  string(pngBytes(4)),
		"jpg":  string(jpgBytes(4)),
		"gif":  "GIF89a------",
		"webp": "RIFF\000\000\000\000WEBP",
	}
	for want, head := range cases {
		if got := ExtFromBytes([]byte(head)); got != want {
			t.Errorf("ExtFromBytes(%q)=%q，期望 %q", head, got, want)
		}
	}
	if ExtFromBytes([]byte("short")) != "" {
		t.Error("过短数据应返回空扩展名")
	}
}

func TestExtractID3v2(t *testing.T) {
	pic := pngBytes(100)
	// 先放一张非正面（type 0），再放正面（type 3），应优先返回正面。
	tag := buildID3v23(apicFrame(pngBytes(20), 0, "image/png"), apicFrame(pic, 3, "image/png"))
	got, err := ExtractBytes(tag)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Data, pic) {
		t.Fatalf("未选中正面封面，长度=%d", len(got.Data))
	}
	if got.MIME != "image/png" || got.PictureType != 3 {
		t.Fatalf("picture=%+v", got)
	}
}

func TestExtractFLAC(t *testing.T) {
	pic := jpgBytes(64)
	got, err := ExtractBytes(buildFLAC(pic, 3))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Data, pic) || got.MIME != "image/png" && got.MIME != "image/jpeg" {
		// FLAC PICTURE 的 MIME 来自块内；这里块写作 image/png，但数据是 jpg——
		// 只要取出数据即可，MIME 按容器声明返回。
		if !bytes.Equal(got.Data, pic) {
			t.Fatalf("FLAC 封面数据不符：长度=%d", len(got.Data))
		}
	}
	if got.PictureType != 3 {
		t.Fatalf("picture=%+v", got)
	}
}

func TestExtractNoCover(t *testing.T) {
	if _, err := ExtractBytes(buildFLAC(nil, 3)); !errors.Is(err, ErrNoCover) {
		t.Errorf("空 FLAC 应返回 ErrNoCover，得到 %v", err)
	}
	// 裸 MP3 帧头无封面。
	if _, err := ExtractBytes([]byte{0xFF, 0xFB, 0x90, 0x00}); !errors.Is(err, ErrNoCover) {
		t.Errorf("裸 MP3 应返回 ErrNoCover，得到 %v", err)
	}
	if _, err := ExtractBytes([]byte("not audio")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("未知格式应返回 ErrUnsupported，得到 %v", err)
	}
}

func TestExtractFileFromAudio(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "song.flac")
	if err := os.WriteFile(path, buildFLAC(pngBytes(32), 3), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ExtractFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Data) != len(pngBytes(32)) {
		t.Fatalf("长度=%d", len(got.Data))
	}
}
