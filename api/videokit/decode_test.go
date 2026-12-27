package videokit

import (
	"encoding/json"
	"testing"
)

func TestSourcesOrderAndSkip(t *testing.T) {
	r := Resolutions{
		LDHash:  "L",
		SDHash:  "S",
		QHDHash: "Q",
		HDHash:  "H",
		FHDHash: "F",
	}
	got := r.Sources("H.264")
	order := []string{"fhd", "hd", "qhd", "sd", "ld"}
	if len(got) != len(order) {
		t.Fatalf("源数量=%d", len(got))
	}
	for i, want := range order {
		if got[i].Quality != want {
			t.Errorf("第 %d 个清晰度=%q，期望 %q", i, got[i].Quality, want)
		}
		if got[i].Codec != "H.264" {
			t.Errorf("codec=%q", got[i].Codec)
		}
	}
	// 空 hash 跳过。
	empty := Resolutions{}.Sources("MKV")
	if len(empty) != 0 {
		t.Fatalf("空 Resolutions 应无源: %v", empty)
	}
}

func TestObjectResolutionsTolerant(t *testing.T) {
	// 任意错形态 → 零值，不 panic、不失败。
	for _, v := range []any{nil, "x", 3, []any{1}} {
		if got := ObjectResolutions(v); got.LDHash != "" {
			t.Errorf("ObjectResolutions(%v) 应为零值", v)
		}
	}
	// 正常对象用 text/optional 语义解码，并保留扩展键。
	src := map[string]any{
		"ld_hash":  "abc",
		"ld_width": "1920", // 数字字符串 → 精确文本
		"extra":    "keep",
	}
	got := ObjectResolutions(src)
	if got.LDHash != "abc" || got.LDWidth == nil || *got.LDWidth != 1920 {
		t.Fatalf("resolutions=%+v", got)
	}
	if _, ok := got.Extension["extra"]; !ok {
		t.Errorf("扩展键 extra 未保留: %v", got.Extension)
	}
}

func TestArtistsFromList(t *testing.T) {
	// null / 空对象 → 空列表。
	for _, v := range []any{nil, map[string]any{}} {
		got, err := ArtistsFromList(v)
		if err != nil || len(got) != 0 {
			t.Fatalf("ArtistsFromList(%v)=%v,%v", v, got, err)
		}
	}
	// 正常 + 封面模板替换 + 扩展键。
	arr := []any{
		map[string]any{"author_id": "5", "author_name": "歌手", "sizable_avatar": "https://img/{size}/a.jpg", "custom": "x"},
	}
	got, err := ArtistsFromList(arr)
	if err != nil || len(got) != 1 {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if got[0].ID == nil || *got[0].ID != 5 || got[0].Name != "歌手" ||
		got[0].AvatarURL != "https://img/240/a.jpg" {
		t.Errorf("artist=%+v", got[0])
	}
	if _, ok := got[0].Extension["custom"]; !ok {
		t.Errorf("artist 扩展键未保留: %v", got[0].Extension)
	}
	// 非数组 → 错误；元素非对象 → 错误。
	if _, err := ArtistsFromList("nope"); err == nil {
		t.Error("非数组应报错")
	}
	if _, err := ArtistsFromList([]any{1}); err == nil {
		t.Error("非对象元素应报错")
	}
}

func TestTagsFromList(t *testing.T) {
	arr := []any{map[string]any{"tag_id": 7, "tag_name": "标签", "x": 1}}
	got, err := TagsFromList(arr)
	if err != nil || len(got) != 1 {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if got[0].TagID == nil || *got[0].TagID != 7 || got[0].TagName != "标签" {
		t.Errorf("tag=%+v", got[0])
	}
	if _, ok := got[0].Extension["x"]; !ok {
		t.Errorf("tag 扩展键未保留")
	}
}

func TestDecodeEnvelopeSemantics(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		status  uint32
		code    int64
		wantErr bool
	}{
		{"ok", `{"status":1,"error_code":0,"data":[1]}`, 1, 0, false},
		{"missing-error-code-defaults-zero", `{"status":2}`, 2, 0, false},
		{"missing-status-fails", `{"error_code":0}`, 0, 0, true},
		{"null-status-fails", `{"status":null,"error_code":0}`, 0, 0, true},
		{"null-error-code-fails", `{"status":1,"error_code":null}`, 0, 0, true},
		{"bad-error-code-fails", `{"status":1,"error_code":"x"}`, 0, 0, true},
		{"not-object-fails", `[1,2]`, 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, code, _, err := DecodeEnvelope([]byte(tc.raw))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望错误，得到 status=%d code=%d", status, code)
				}
				return
			}
			if err != nil || status != tc.status || code != tc.code {
				t.Fatalf("status=%d code=%d err=%v", status, code, err)
			}
		})
	}
}

func TestFillExtensionSkipsKnownAndExtensionKey(t *testing.T) {
	type sample struct {
		A         string                     `json:"a"`
		Hidden    string                     `json:"-"`
		Extension map[string]json.RawMessage `json:"extension"`
	}
	s := sample{}
	FillExtension(map[string]any{"a": "1", "b": 2, "extension": 3}, &s)
	if _, ok := s.Extension["a"]; ok {
		t.Error("已知键 a 不应进扩展")
	}
	if _, ok := s.Extension["extension"]; ok {
		t.Error("extension 键不应重复进扩展")
	}
	if _, ok := s.Extension["b"]; !ok {
		t.Error("未知键 b 应进扩展")
	}
}
