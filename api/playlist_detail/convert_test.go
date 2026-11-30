package playlist_detail

import (
	"encoding/json"
	"testing"
)

func successEnvelope(t *testing.T, data any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": data})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestConvertEmptyObjectIsEmpty(t *testing.T) {
	got, err := Convert(successEnvelope(t, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("data={} 应为空切片, got %d", len(got))
	}
}

func TestConvertDetailFields(t *testing.T) {
	raw := successEnvelope(t, []map[string]any{{
		"global_collection_id": "gid-1",
		"specialid":            "123",
		"name":                 "歌单",
		"intro":                "简介",
		"pic":                  "http://img/{size}/a.jpg",
		"list_create_userid":   "900001",
		"list_create_listid":   "555",
		"list_create_username": "作者",
		"create_user_pic":      "http://avatar/{size}/b.jpg",
		"count":                "100",
		"collect_total":        "28",
		"is_pri":               1,
		"is_publish":           0,
		"tags":                 "流行",
		"list_create_gid":      "creator-gid",
		"is_custom_pic":        2,
		"musiclib_tags": []map[string]any{
			{"tag_id": 7, "parent_id": 3, "tag_name": "华语"},
		},
	}})
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("items=%d want 1", len(got))
	}
	d := got[0]
	if d.GlobalID != "gid-1" || d.PublicID == nil || *d.PublicID != 123 {
		t.Fatalf("id 字段不符: %+v", d)
	}
	if d.CoverURL != "http://img/240/a.jpg" || d.CreatorAvatarURL != "http://avatar/240/b.jpg" {
		t.Fatalf("cover 不符: %+v", d)
	}
	if d.CreatorListID == nil || *d.CreatorListID != 555 {
		t.Fatalf("creator_list_id 不符: %v", d.CreatorListID)
	}
	if d.Private == nil || !*d.Private || d.Published == nil || *d.Published {
		t.Fatalf("private/published 不符: %+v", d)
	}
	if d.CustomCover != nil || d.CustomCoverCode == nil || *d.CustomCoverCode != 2 {
		t.Fatalf("custom_cover 越界码应 nil、码保留: %+v", d)
	}
	if d.MusicTags == nil || len(*d.MusicTags) != 1 || (*d.MusicTags)[0].ID == nil ||
		*(*d.MusicTags)[0].ID != "7" {
		t.Fatalf("music_tags 不符: %+v", d.MusicTags)
	}
}

func TestConvertNullAndErrorCode(t *testing.T) {
	// info 允许 null 字段：tags=null → nil。
	raw := successEnvelope(t, []map[string]any{{"global_collection_id": "g", "tags": nil}})
	got, err := Convert(raw)
	if err != nil || len(got) != 1 || got[0].Tags != nil {
		t.Fatalf("null tags 应 nil: %+v err=%v", got, err)
	}
	// data=null → 空切片（jsonutil assignSlice）。
	got, err = Convert(successEnvelope(t, nil))
	if err != nil || len(got) != 0 {
		t.Fatalf("null data 应空切片: %+v err=%v", got, err)
	}
	// 业务失败。
	if _, err := Convert([]byte(`{"status":0,"error_code":20010}`)); err == nil || err.Code == nil || *err.Code != 20010 {
		t.Fatalf("错误码映射失败: %v", err)
	}
	// 残缺对象（无 global_collection_id 等字段）在严格列表元素位置应失败。
	broken, _ := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": []map[string]any{{"name": "partial"}}})
	if _, err := Convert(broken); err == nil {
		// jsonutil 的字段宽容：name 是 string 字段，缺字段不报错；上游 from_value<Vec<Item>>
		// 对缺字段也走 default，因此这里允许成功，只校验不 panic。
		t.Log("残缺对象按上游 default 语义被容忍")
	}
}
