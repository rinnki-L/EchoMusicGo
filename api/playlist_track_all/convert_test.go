package playlist_track_all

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

func TestConvertPublicTracksNoOffset(t *testing.T) {
	// 对齐 contracts.rs:585-625：duration_ms=342047（即毫秒，无偏移），title="以父之名"。
	raw := successEnvelope(t, map[string]any{
		"count": "2",
		"songs": []map[string]any{{
			"mixsongid":     "32100648",
			"hash":          "song-hash",
			"name":          "周杰伦 - 以父之名.mp3",
			"timelen":       342047,
			"album_id":      "2603117",
			"albuminfo":     map[string]any{"id": 7, "name": "叶惠美"},
			"singerinfo":    []map[string]any{{"id": 3520, "name": "周杰伦"}},
			"cover":         "http://img/{size}/c.jpg",
			"privilege":     10,
			"sort":          "0",
			"has_obbligato": 1,
		}},
	})
	got, err := Convert(raw, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("items=%d", len(got.Items))
	}
	item := got.Items[0]
	if item.Song.DurationMS == nil || *item.Song.DurationMS != 342047 {
		t.Fatalf("duration_ms=%v want 342047", item.Song.DurationMS)
	}
	if item.Song.Title != "以父之名" {
		t.Fatalf("title=%q want 以父之名", item.Song.Title)
	}
	if item.Song.ID != "32100648" || item.Song.Artists == nil ||
		len(item.Song.Artists) != 1 || item.Song.Artists[0].ID == nil ||
		*item.Song.Artists[0].ID != 3520 {
		t.Fatalf("song id/artists 不符: %+v", item.Song)
	}
	if item.Song.HasAccompaniment == nil || !*item.Song.HasAccompaniment {
		t.Fatalf("SongSummary 未带伴奏标记: %+v", item.Song)
	}
	if item.Metadata.SourceFileName != "周杰伦 - 以父之名.mp3" {
		t.Fatalf("source_file_name=%q", item.Metadata.SourceFileName)
	}
	if item.Song.AlbumTitle == nil || *item.Song.AlbumTitle != "叶惠美" {
		t.Fatalf("album_title 不符: %v", item.Song.AlbumTitle)
	}
	if got.Total == nil || *got.Total != 2 || got.Page == nil || *got.Page != 1 ||
		got.PageSize == nil || *got.PageSize != 2 {
		t.Fatalf("page 元数据不符: %+v", got)
	}
}

func TestConvertTitleFilenameFallback(t *testing.T) {
	// 歌手名为空时从文件名前缀推断展示艺人（无 id）。
	raw := successEnvelope(t, map[string]any{
		"songs": []map[string]any{{
			"name":       "张学友 - 吻别.WAV",
			"singerinfo": []map[string]any{{"name": ""}},
		}},
	})
	got, err := Convert(raw, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	item := got.Items[0]
	if item.Song.Title != "吻别" {
		t.Fatalf("title=%q", item.Song.Title)
	}
	if len(item.Song.Artists) != 1 || item.Song.Artists[0].ID != nil ||
		item.Song.Artists[0].Name != "张学友" {
		t.Fatalf("filename artist 不符: %+v", item.Song.Artists)
	}
}

func TestConvertNullEmptyAndErrorCode(t *testing.T) {
	// songs=null → 空。
	got, err := Convert(successEnvelope(t, map[string]any{"songs": nil}), 1, 10)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("null songs 应空: %+v err=%v", got, err)
	}
	// business code 20010。
	if _, err := Convert([]byte(`{"status":0,"error_code":20010}`), 1, 10); err == nil ||
		err.Code == nil || *err.Code != 20010 {
		t.Fatalf("20010 映射失败: %v", err)
	}
	// 坏信封。
	if _, err := Convert([]byte(`{"status":1}`), 1, 10); err == nil {
		t.Fatal("缺 error_code 应报错")
	}
}
