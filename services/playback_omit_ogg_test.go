package services

import (
	"context"
	"testing"
)

func TestOmitOggForFormats(t *testing.T) {
	cases := []struct {
		name    string
		formats []string
		want    bool
	}{
		{"nil", nil, false},
		{"empty", []string{}, false},
		{"has_ogg", []string{"mp3", "ogg"}, false},
		{"has_ogg_case", []string{"OGG"}, false},
		{"has_opus", []string{"opus"}, false},
		{"no_ogg", []string{"mp3", "flac"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := omitOggForFormats(tc.formats); got != tc.want {
				t.Fatalf("omitOgg=%v, want %v", got, tc.want)
			}
		})
	}
}

// TestPlaybackResolveOmitOggFromOutputFormats 验证生产取址链会把设备格式
// provider 的结果传给 tracker 的 need_ogg 开关。
func TestPlaybackResolveOmitOggFromOutputFormats(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	s := NewPlayback(st, lib, c, nil)
	s.SetOutputFormatsProvider(func() []string { return []string{"mp3", "flac"} })
	if _, err := s.Resolve(context.Background(), testSong()); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.endpoints[2].Params["need_ogg"]; ok {
		t.Fatalf("设备不支持 ogg 时不应带 need_ogg: %v", c.endpoints[2].Params)
	}
}

// TestPlaybackResolveKeepsNeedOggWithEmptyOrOggFormats 验证没有格式限制或
// 设备支持 ogg 时仍发送 need_ogg=1。
func TestPlaybackResolveKeepsNeedOggWithEmptyOrOggFormats(t *testing.T) {
	for _, formats := range [][]string{nil, {"ogg"}} {
		st := loggedInStore(t)
		lib := openLibrary(t)
		c := &fakeClient{responses: playbackChain()}
		s := NewPlayback(st, lib, c, nil)
		fs := formats
		s.SetOutputFormatsProvider(func() []string { return fs })
		if _, err := s.Resolve(context.Background(), testSong()); err != nil {
			t.Fatal(err)
		}
		if got := c.endpoints[2].Params["need_ogg"]; got != "1" {
			t.Fatalf("formats=%v 时 need_ogg=%q，应为 1", formats, got)
		}
	}
}

// TestPlaybackResolveOnlyOpusDeviceKeepsNeedOgg 边界：设备只声明 audio/opus
// 或 audio/x-opus 时，格式解析应按支持 ogg 处理，端到端仍发送 need_ogg=1。
func TestPlaybackResolveOnlyOpusDeviceKeepsNeedOgg(t *testing.T) {
	for _, protocolInfo := range []string{
		"http-get:*:audio/opus:*",
		"http-get:*:audio/x-opus:*",
	} {
		st := loggedInStore(t)
		lib := openLibrary(t)
		c := &fakeClient{responses: playbackChain()}
		s := NewPlayback(st, lib, c, nil)
		info := protocolInfo
		s.SetOutputFormatsProvider(func() []string { return audioFormatsFromProtocolInfo(info) })
		if _, err := s.Resolve(context.Background(), testSong()); err != nil {
			t.Fatal(err)
		}
		if got := c.endpoints[2].Params["need_ogg"]; got != "1" {
			t.Fatalf("protocolInfo=%q 仅 opus 设备应保留 need_ogg=1，得 %q", protocolInfo, got)
		}
	}
}
