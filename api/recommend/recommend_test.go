package recommend

import (
	"encoding/json"
	"math"
	"testing"

	"probe/domain"
)

// TestDecimal 对齐 recommendation_song.rs:154 decimal() 语义与调用点
// （:203 id、:208 is_publish、top_playlist.rs:154 category_id）。
func TestDecimal(t *testing.T) {
	tests := []struct {
		s    string
		want bool
	}{
		{"123", true},
		{"0", true},
		{"00123", true},
		{"+123", true}, // Rust u64::from_str 接受 '+'
		{"32042818", true},
		{"18446744073709551615", true}, // u64::MAX
		{"", false},
		{"-1", false},
		{"1.5", false},
		{"1e3", false},
		{" 123", false},
		{"123 ", false},
		{"18446744073709551616", false}, // 溢出
		{"abc", false},
	}
	for _, tc := range tests {
		if got := Decimal(tc.s); got != tc.want {
			t.Errorf("Decimal(%q)=%v，期望 %v", tc.s, got, tc.want)
		}
	}
}

// fixedSongJSON 是一段自造固定向量，覆盖 6 档资源、time_length 秒×1000、
// singerinfo、trans_param（ogg）、tags、ips_tags、mv。
const fixedSongJSON = `{
  "album_audio_id": "123",
  "album_id": "ALB",
  "hash": "MAINHASH",
  "songname": "Test Song",
  "album_name": "Test Album",
  "time_length": 265,
  "sizable_cover": "https://img/{size}/cover.jpg",
  "privilege": 8,
  "songid": 98765,
  "singerinfo": [
    {"id":"111","name":"Singer A","is_publish":"1"},
    {"id":"222","name":"Singer B","is_publish":"bad"}
  ],
  "ori_audio_name": "Original",
  "official_songname": "Official",
  "suffix_audio_name": " (Live)",
  "album_audio_remark": "remark",
  "filename": "test.mp3",
  "language": "普通话",
  "publish_date": "2026-01-01",
  "is_publish": 1,
  "is_original": 2,
  "has_accompany": 1,
  "pay_type": 3,
  "fail_process": 4,
  "old_cpy": 5,
  "hash_128": "H128", "hash_192": "H192", "hash_320": "H320",
  "hash_flac": "HFLAC", "hash_ape": "HAPE", "hash_other": "HOTHER",
  "filesize_128": 1000, "filesize_320": 4000,
  "timelength_320": 265000,
  "bitrate": 128,
  "extname": "mp3",
  "mv_hash": "MVHASH", "mv_type": 7,
  "trans_param": {
    "ogg_128_hash": "OGG128", "ogg_128_filesize": 500,
    "cpy_attr0": "18446744073709551615",
    "union_cover": "https://img/{size}/o.jpg"
  },
  "tags": [{"tag_id":"t1","tag_name":"流行","parent_id":"p1"}],
  "ips_tags": [{"ip_id":"ip1","name":"IP","pid":"pp1"}],
  "rec_copy_write": "headline",
  "rec_sub_copy_write": "detail",
  "rank_label": "No.1"
}`

// TestSongFixedVector 对齐 recommendation_song.rs:158-295 的固定向量：
// 2 档 ogg（来自 trans_param）+ 6 档音质资源；duration 秒×1000；
// singerinfo→ArtistRef；cover 模板替换；ids 走 decimal。
func TestSongFixedVector(t *testing.T) {
	got, err := Song([]byte(fixedSongJSON))
	if err != nil {
		t.Fatalf("Song 意外错误: %v", err)
	}

	// SongSummary
	if got.ID != "123" || got.Hash != "MAINHASH" || got.Title != "Test Song" ||
		got.AlbumID != "ALB" || got.AlbumTitle == nil || *got.AlbumTitle != "Test Album" {
		t.Errorf("SongSummary=%+v", got.SongSummary)
	}
	if got.DurationMS == nil || *got.DurationMS != 265000 {
		t.Errorf("duration_ms=%v，期望 265000", got.DurationMS)
	}
	if got.CoverURL != "https://img/240/cover.jpg" {
		t.Errorf("cover=%q", got.CoverURL)
	}
	if got.Privilege == nil || *got.Privilege != 8 {
		t.Errorf("privilege=%v", got.Privilege)
	}

	// artists（顺序、id decimal、is_publish→publication_code）
	if len(got.Metadata.Artists) != 2 || got.Metadata.Artists[0].ID == nil || *got.Metadata.Artists[0].ID != 111 ||
		got.Metadata.Artists[0].Name != "Singer A" || got.Metadata.Artists[0].PublicationCode == nil ||
		*got.Metadata.Artists[0].PublicationCode != 1 {
		t.Errorf("artists=%+v", got.Metadata.Artists)
	}
	if got.Metadata.Artists[1].ID == nil || *got.Metadata.Artists[1].ID != 222 || got.Metadata.Artists[1].PublicationCode != nil {
		t.Errorf("artist[1] bad is_publish 应 nil: %+v", got.Metadata.Artists[1])
	}
	if len(got.SongSummary.Artists) != 2 || *got.SongSummary.Artists[0].ID != 111 ||
		got.SongSummary.Artists[1].Name != "Singer B" {
		t.Errorf("ArtistRef=%+v", got.SongSummary.Artists)
	}

	// 7 档资源：ogg_128（trans_param 有 hash）+ 6 档；ogg_320 缺字段不生成。
	resources := got.Metadata.Resources
	if len(resources) != 7 {
		t.Fatalf("resources len=%d，期望 7", len(resources))
	}

	// 128 档 duration=265000，bitrate=128000；320 档 duration=265000000（timelength_320 秒×1000）
	byQuality := qualityMap(resources)
	if r := byQuality["128"]; r == nil || r.DurationMS == nil || *r.DurationMS != 265000 ||
		r.BitRateBPS == nil || *r.BitRateBPS != 128000 ||
		r.Extension == nil || *r.Extension != "mp3" {
		t.Errorf("128 档=%+v", r)
	}
	if r := byQuality["320"]; r == nil || r.DurationMS == nil || *r.DurationMS != 265000000 {
		t.Errorf("320 档=%+v", r)
	}
	if r := byQuality["192"]; r == nil || r.DurationMS != nil || r.BitRateBPS != nil {
		t.Errorf("192 档应无 duration/bitrate: %+v", r)
	}
	if r := byQuality["ogg_128"]; r == nil || r.Hash == nil || *r.Hash != "OGG128" ||
		r.Extension == nil || *r.Extension != "ogg" {
		t.Errorf("ogg_128=%+v", r)
	}

	// rights：trans_param 的 cpy_attr0 精确解码（u64.MAX）+ union_cover 替换
	if got.Metadata.Rights.CopyrightAttributes == nil || *got.Metadata.Rights.CopyrightAttributes != math.MaxUint64 {
		t.Errorf("rights.cpy_attr0=%v", got.Metadata.Rights.CopyrightAttributes)
	}
	if got.Metadata.Rights.CoverURL == nil || *got.Metadata.Rights.CoverURL != "https://img/240/o.jpg" {
		t.Errorf("rights.cover=%v", got.Metadata.Rights.CoverURL)
	}

	// 元数据杂项
	if got.Metadata.Language == nil || *got.Metadata.Language != "普通话" ||
		got.Metadata.OriginalTitle == nil || *got.Metadata.OriginalTitle != "Original" ||
		got.Metadata.HasAccompaniment == nil || !*got.Metadata.HasAccompaniment ||
		got.Metadata.AccompanimentCode == nil || *got.Metadata.AccompanimentCode != 1 {
		t.Errorf("metadata=%+v", got.Metadata)
	}
	if len(got.Metadata.Videos) != 1 || got.Metadata.Videos[0].Hash == nil ||
		*got.Metadata.Videos[0].Hash != "MVHASH" || got.Metadata.Videos[0].Kind == nil ||
		*got.Metadata.Videos[0].Kind != 7 {
		t.Errorf("videos=%+v", got.Metadata.Videos)
	}
	if len(got.Metadata.Tags) != 1 || got.Metadata.Tags[0].ID == nil || *got.Metadata.Tags[0].ID != "t1" {
		t.Errorf("tags=%+v", got.Metadata.Tags)
	}
	if len(got.Metadata.IPTags) != 1 || got.Metadata.IPTags[0].ID == nil || *got.Metadata.IPTags[0].ID != "ip1" {
		t.Errorf("ip_tags=%+v", got.Metadata.IPTags)
	}
	if got.Metadata.Recommendation.Headline != "headline" || got.Metadata.Recommendation.Detail != "detail" ||
		got.Metadata.Recommendation.RankLabel == nil || *got.Metadata.Recommendation.RankLabel != "No.1" {
		t.Errorf("recommendation=%+v", got.Metadata.Recommendation)
	}
}

func qualityMap(rs []domain.AudioResource) map[string]*domain.AudioResource {
	m := make(map[string]*domain.AudioResource, len(rs))
	for i := range rs {
		r := rs[i]
		m[r.Quality] = &r
	}
	return m
}

func resourceQualities(rs []domain.AudioResource) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.Quality)
	}
	return out
}

// TestSongResourceCount 明确资源数量：ogg_128（trans_param 有 hash）+ 6 档 = 7。
func TestSongResourceCount(t *testing.T) {
	got, err := Song([]byte(fixedSongJSON))
	if err != nil {
		t.Fatal(err)
	}
	q := resourceQualities(got.Metadata.Resources)
	want := []string{"ogg_128", "128", "192", "320", "flac", "ape", "other"}
	if !equalStrings(q, want) {
		t.Errorf("qualities=%v，期望 %v", q, want)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestSongEdgeCases：数字字符串、缺字段、null、溢出、IP tags 两种形态。
func TestSongEdgeCases(t *testing.T) {
	t.Run("numeric strings and missing fields", func(t *testing.T) {
		raw := map[string]any{
			"album_audio_id": json.Number("123"),
			"time_length":    json.Number("10"),
			"bitrate":        json.Number("320"),
			"hash_128":       json.Number("12345"), // text() → "12345"
			"sizable_cover":  "",
		}
		got, err := Song(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != "123" {
			t.Errorf("id=%q，期望 \"123\"", got.ID)
		}
		if got.DurationMS == nil || *got.DurationMS != 10000 {
			t.Errorf("duration=%v", got.DurationMS)
		}
		if got.Metadata.Resources[0].Hash == nil || *got.Metadata.Resources[0].Hash != "12345" {
			t.Errorf("128 hash=%v", got.Metadata.Resources[0].Hash)
		}
		if len(got.Metadata.Artists) != 0 || len(got.Metadata.Tags) != 0 || len(got.Metadata.IPTags) != 0 {
			t.Errorf("缺字段应得空集合: %+v", got.Metadata)
		}
	})

	t.Run("overflow seconds/bitrate", func(t *testing.T) {
		raw := map[string]any{
			"time_length":    json.Number("18446744073709551615"),
			"bitrate":        json.Number("18446744073709551615"),
			"timelength_320": json.Number("18446744073709551615"),
		}
		got, err := Song(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got.DurationMS != nil {
			t.Errorf("time_length 溢出应 nil: %v", *got.DurationMS)
		}
		m := qualityMap(got.Metadata.Resources)
		if m["128"].DurationMS != nil || m["128"].BitRateBPS != nil || m["320"].DurationMS != nil {
			t.Errorf("溢出字段应 nil: 128=%+v 320=%+v", m["128"], m["320"])
		}
	})

	t.Run("ip_tags entry and empty object", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			raw  any
			want int
		}{
			{"entry", map[string]any{"ips_tags": map[string]any{"ip_id": "x", "name": "n"}}, 1},
			{"empty entry", map[string]any{"ips_tags": map[string]any{}}, 0},
			{"null", map[string]any{"ips_tags": nil}, 0},
			{"list", map[string]any{"ips_tags": []any{map[string]any{"ip_id": "a"}}}, 1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, err := Song(tc.raw)
				if err != nil {
					t.Fatal(err)
				}
				if len(got.Metadata.IPTags) != tc.want {
					t.Errorf("ip_tags=%+v，期望 %d 条", got.Metadata.IPTags, tc.want)
				}
			})
		}
	})

	t.Run("nil input", func(t *testing.T) {
		got, err := Song(nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Metadata.Resources) != 6 {
			t.Errorf("空输入应有 6 档资源，得到 %d", len(got.Metadata.Resources))
		}
	})
}
