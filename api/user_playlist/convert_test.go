package user_playlist

import (
	"encoding/json"
	"testing"

	"probe/apierr"
)

func successEnvelope(t *testing.T, data any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": data})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestConvertFullPageCounts(t *testing.T) {
	// 对齐 contracts.rs:530-559：collection_count=28 不能加到 total=32。
	items := make([]map[string]any, 32)
	for i := range items {
		items[i] = map[string]any{
			"listid":                900001 + i,
			"global_collection_id": "gid-" + string(rune('a'+i%26)),
			"name":                 "列表",
			"pic":                  "http://img/{size}/p.jpg",
			"type":                 0,
			"is_edit":              1,
			"is_def":               1,
		}
	}
	raw := successEnvelope(t, map[string]any{
		"info":            items,
		"userid":          123,
		"total_ver":       979,
		"list_count":      32,
		"collect_count":   28,
		"album_count":     5,
	})
	got, err := Convert(raw, 1, 100)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if n := got.Page.Total; n == nil || *n != 32 {
		t.Fatalf("total=%v, want 32 (不加 collection_count)", n)
	}
	if n := got.CollectionCount; n == nil || *n != 28 {
		t.Fatalf("collection_count=%v, want 28", n)
	}
	if len(got.Page.Items) != 32 {
		t.Fatalf("items=%d, want 32", len(got.Page.Items))
	}
	first := got.Page.Items[0]
	if first.Kind != KindOwned || first.Editable == nil || !*first.Editable {
		t.Fatalf("首项 kind/editable 不符: %+v", first)
	}
	if first.CoverURL != "http://img/240/p.jpg" {
		t.Fatalf("cover_url=%q", first.CoverURL)
	}
	if first.DescriptionPresent || first.TagsPresent {
		t.Fatal("缺失 intro/tags 应为 present=false")
	}
}

func TestConvertKindMapping(t *testing.T) {
	data := map[string]any{"info": []map[string]any{
		{"type": 0}, {"type": 1}, {"type": 99}, {}, {"type": "1"},
	}}
	got, err := Convert(successEnvelope(t, data), 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []CloudPlaylistKind{KindOwned, KindCollected, KindUnknown, KindUnknown, KindCollected}
	for i, w := range want {
		if got.Page.Items[i].Kind != w {
			t.Errorf("items[%d].Kind=%q want %q", i, got.Page.Items[i].Kind, w)
		}
	}
}

func TestConvertNullAndNumberStrings(t *testing.T) {
	// info=null → 空数组；数字字符串精确解码（含 + 前缀）。
	raw := successEnvelope(t, map[string]any{
		"info":          nil,
		"userid":        "+900001",
		"list_count":    "32",
		"collect_count": "28",
	})
	got, err := Convert(raw, 2, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Page.Items) != 0 {
		t.Fatalf("null info 应为空数组，得到 %d", len(got.Page.Items))
	}
	if got.UserID == nil || *got.UserID != 900001 {
		t.Fatalf("userid 数字字符串解码失败: %v", got.UserID)
	}
	if got.Page.Total == nil || *got.Page.Total != 32 {
		t.Fatalf("list_count 数字字符串解码失败: %v", got.Page.Total)
	}
	if got.Page.Page == nil || *got.Page.Page != 2 || got.Page.PageSize == nil || *got.Page.PageSize != 5 {
		t.Fatal("page/page_size 未按入参注入")
	}
}

func TestConvertErrorCodeMapping(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		kind string
		code int64
	}{
		{"auth-20017", `{"status":0,"error_code":20017}`, apierr.KindAuthentication, 20017},
		{"business-500", `{"status":0,"error_code":500}`, apierr.KindBusiness, 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw), 1, 10)
			if err == nil {
				t.Fatal("期望错误")
			}
			if err.Kind != tc.kind {
				t.Errorf("kind=%q want %q", err.Kind, tc.kind)
			}
			if err.Code == nil || *err.Code != tc.code {
				t.Errorf("code=%v want %d", err.Code, tc.code)
			}
		})
	}
}

func TestConvertOverflowAndMalformed(t *testing.T) {
	// 越界数字不能吞成 0：uint32 字段 source 收到超过 uint32 的值。
	raw := successEnvelope(t, map[string]any{"info": []map[string]any{{"source": 4294967296}}})
	if _, err := Convert(raw, 1, 10); err == nil {
		t.Fatal("越界 source(uint32) 应报错")
	}
	// info={} 上游归一为空数组（jsonutil assignSlice）；info 为标量则 decode 失败。
	raw = successEnvelope(t, map[string]any{"info": map[string]any{}})
	got, err := Convert(raw, 1, 10)
	if err != nil || len(got.Page.Items) != 0 {
		t.Fatalf("info={} 应为空数组: got=%v err=%v", got, err)
	}
	raw = successEnvelope(t, map[string]any{"info": []any{123}})
	if _, err := Convert(raw, 1, 10); err == nil {
		t.Fatal("info 列表含标量元素应报错")
	}
	// 坏信封缺 error_code。
	if _, err := Convert([]byte(`{"status":1}`), 1, 10); err == nil {
		t.Fatal("缺 error_code 应报错")
	}
}
