package top_playlist

import "testing"

// TestConvertEmptyOptionalsStaySome 对齐 top_playlist.rs:111-123：
// creator_avatar_url / description / published_at 恒为 Some（空串也保留），
// 不因空串折叠成 None。
func TestConvertEmptyOptionalsStaySome(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"special_list":[
		{"global_collection_id":"g","pic":"","intro":"","publishtime":""}]}}`)
	got, err := Convert(raw)
	if err != nil || len(got) != 1 {
		t.Fatalf("convert: %+v %v", got, err)
	}
	md := got[0].Metadata
	if md.CreatorAvatarURL == nil || *md.CreatorAvatarURL != "" {
		t.Fatalf("creator_avatar_url=%v，空串应保留 Some(\"\")", md.CreatorAvatarURL)
	}
	if md.Description == nil || *md.Description != "" {
		t.Fatalf("description=%v，空串应保留 Some(\"\")", md.Description)
	}
	if md.PublishedAt == nil || *md.PublishedAt != "" {
		t.Fatalf("published_at=%v，空串应保留 Some(\"\")", md.PublishedAt)
	}
}
