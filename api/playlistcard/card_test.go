package playlistcard

import (
	"encoding/json"
	"testing"
)

// 共享 DTO 的 JSON 契约：字段名与上游 top_playlist.rs:66-93 的 PlaylistCard /
// PlaylistMetadata 一一对应。差异：上游 Option 字段无 skip_serializing_if，
// 序列化出 `"song_count":null`；Go 侧带 omitempty，nil 时整键省略。已写入
// 任务报告，这里钉住 Go 侧现状（消费方按"键可缺"读即可）。
func TestPlaylistCardJSONShape(t *testing.T) {
	card := PlaylistCard{
		ID:        "g-1",
		Title:     "热歌",
		Creator:   "小编",
		CoverURL:  "https://c/{size}.jpg",
		SongCount: u64Ptr(50),
		Metadata: PlaylistMetadata{
			PublicID:          u64Ptr(7),
			AlternateGlobalID: strPtr("alt"),
			CreatorID:         u64Ptr(9),
			CreatorAvatarURL:  strPtr("https://a.jpg"),
			Description:       strPtr("描述"),
			Tags:              []PlaylistTag{{ID: "t1", Name: "流行"}},
			PlayCount:         u64Ptr(123),
			CollectionCount:   u64Ptr(4),
			PublishedAt:       strPtr("2026-01-01"),
			SourceCode:        i64Ptr(-1),
			KindCode:          u32Ptr(3),
			AlternateCoverURL: strPtr("https://b.jpg"),
		},
	}
	raw, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "title", "creator", "cover_url", "song_count", "metadata"} {
		if _, ok := obj[key]; !ok {
			t.Errorf("缺键 %s: %s", key, raw)
		}
	}
	meta, ok := obj["metadata"].(map[string]any)
	if !ok {
		t.Fatalf("metadata 不是对象: %s", raw)
	}
	for _, key := range []string{
		"public_id", "alternate_global_id", "creator_id", "creator_avatar_url",
		"description", "tags", "play_count", "collection_count", "published_at",
		"source_code", "kind_code", "alternate_cover_url",
	} {
		if _, ok := meta[key]; !ok {
			t.Errorf("metadata 缺键 %s: %s", key, raw)
		}
	}
	if meta["source_code"] != float64(-1) {
		t.Errorf("source_code 应为有符号: %v", meta["source_code"])
	}
}

// 零值卡片：可选字段全部省略，字符串字段保留空串（与上游无 skip 的 String 一致）。
func TestPlaylistCardZeroValueJSON(t *testing.T) {
	raw, err := json.Marshal(PlaylistCard{})
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	if _, ok := obj["song_count"]; ok {
		t.Errorf("nil song_count 不应序列化: %s", raw)
	}
	meta, _ := obj["metadata"].(map[string]any)
	for _, key := range []string{"public_id", "creator_id", "description", "tags", "play_count", "kind_code"} {
		if _, ok := meta[key]; ok {
			t.Errorf("nil metadata.%s 不应序列化: %s", key, raw)
		}
	}
	// 无 omitempty 的字段必须出现，哪怕为空串。
	for _, key := range []string{"id", "title", "creator", "cover_url"} {
		if value, ok := obj[key]; !ok || value != "" {
			t.Errorf("字段 %s=%v，期望空串存在: %s", key, value, raw)
		}
	}
}

// 反序列化：缺字段 → 零值；null → nil 指针；未知键忽略（解码侧两版一致）。
func TestPlaylistCardDecodeTolerance(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"空对象", `{}`},
		{"null 元数据", `{"id":"1","metadata":null}`},
		{"缺 metadata", `{"id":"1","title":"t"}`},
		{"未知键", `{"id":"1","unknown":{"deep":1},"metadata":{"extra":true}}`},
		{"显式 null", `{"id":null,"song_count":null,"metadata":{"public_id":null,"tags":null}}`},
	}
	for _, c := range cases {
		var card PlaylistCard
		if err := json.Unmarshal([]byte(c.raw), &card); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if card.Metadata.Tags != nil && len(card.Metadata.Tags) != 0 {
			t.Errorf("%s: tags=%+v", c.name, card.Metadata.Tags)
		}
	}
	var card PlaylistCard
	if err := json.Unmarshal([]byte(`{"id":"1","song_count":50,"metadata":{"kind_code":3,"tags":[{"id":"a","name":"b"}]}}`), &card); err != nil {
		t.Fatal(err)
	}
	if card.SongCount == nil || *card.SongCount != 50 {
		t.Fatalf("song_count=%v", card.SongCount)
	}
	if card.Metadata.KindCode == nil || *card.Metadata.KindCode != 3 {
		t.Fatalf("kind_code=%v", card.Metadata.KindCode)
	}
	if len(card.Metadata.Tags) != 1 || card.Metadata.Tags[0].ID != "a" {
		t.Fatalf("tags=%+v", card.Metadata.Tags)
	}
}

func TestPlaylistCardRoundTrip(t *testing.T) {
	card := PlaylistCard{
		ID: "1", Title: "t", Creator: "c", CoverURL: "u",
		SongCount: u64Ptr(2),
		Metadata:  PlaylistMetadata{Tags: []PlaylistTag{{ID: "x", Name: "y"}}},
	}
	raw, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	var back PlaylistCard
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.ID != card.ID || back.Title != card.Title || back.SongCount == nil || *back.SongCount != 2 {
		t.Fatalf("往返丢字段: %+v", back)
	}
	if len(back.Metadata.Tags) != 1 || back.Metadata.Tags[0].Name != "y" {
		t.Fatalf("tags 往返失败: %+v", back.Metadata.Tags)
	}
}

func u64Ptr(v uint64) *uint64 { return &v }
func u32Ptr(v uint32) *uint32 { return &v }
func i64Ptr(v int64) *int64   { return &v }
func strPtr(v string) *string { return &v }
