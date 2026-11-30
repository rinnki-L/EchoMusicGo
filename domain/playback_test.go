package domain

import (
	"encoding/json"
	"testing"
)

// 样本形状对齐 module/song_url_auth.rs:60-75 的 PlaybackSource 与
// song_url_auth_merge.rs:36-52 的 Query；取值参照
// crates/echo-api/tests/contracts.rs:850-940（duration 271000 / standard 271151）
// 与 api/playback/playback.go 的 wireTracker→PlaybackSource 映射。

// TestPlaybackSourceDecode：url/backupUrl 数组、camel-case 数值已由 M3
// 换成 snake_case DTO 名；浮点响度字段允许数字字符串。
func TestPlaybackSourceDecode(t *testing.T) {
	raw := `{"hash":"8f19054f7ee833dcf695433c4c6815c9",
	         "urls":["http://fs.open.kugou.com/a.mp3","http://fs.open.kugou.com/b.mp3"],
	         "backup_urls":["http://other/c.mp3"],
	         "file_size_bytes":"4376405","bit_rate_bps":320000,
	         "duration_ms":271000,"standard_duration_ms":271151,
	         "extension":"mp3","file_name":"周杰伦 - 晴天.mp3","file_head":"2048",
	         "loudness":-5.5,"peak":"0.98","gain":-1.5}`
	var s PlaybackSource
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	if s.Hash != "8f19054f7ee833dcf695433c4c6815c9" {
		t.Fatalf("hash=%q", s.Hash)
	}
	if len(s.URLs) != 2 || s.URLs[0] != "http://fs.open.kugou.com/a.mp3" {
		t.Fatalf("urls=%v", s.URLs)
	}
	if len(s.BackupURLs) != 1 || s.BackupURLs[0] != "http://other/c.mp3" {
		t.Fatalf("backup_urls=%v", s.BackupURLs)
	}
	if s.FileSizeBytes == nil || *s.FileSizeBytes != 4376405 {
		t.Fatalf("file_size_bytes=%v", s.FileSizeBytes)
	}
	if s.BitRateBPS == nil || *s.BitRateBPS != 320000 {
		t.Fatalf("bit_rate_bps=%v", s.BitRateBPS)
	}
	if s.DurationMS == nil || *s.DurationMS != 271000 {
		t.Fatalf("duration_ms=%v", s.DurationMS)
	}
	if s.StandardDurationMS == nil || *s.StandardDurationMS != 271151 {
		t.Fatalf("standard_duration_ms=%v", s.StandardDurationMS)
	}
	if s.Extension != "mp3" || s.FileName != "周杰伦 - 晴天.mp3" {
		t.Fatalf("extension/file_name=%q/%q", s.Extension, s.FileName)
	}
	if s.FileHead == nil || *s.FileHead != 2048 {
		t.Fatalf("file_head=%v", s.FileHead)
	}
	if s.Loudness == nil || *s.Loudness != -5.5 {
		t.Fatalf("loudness=%v", s.Loudness)
	}
	if s.Peak == nil || *s.Peak != 0.98 {
		t.Fatalf("peak=%v，数字字符串应解出", s.Peak)
	}
	if s.Gain == nil || *s.Gain != -1.5 {
		t.Fatalf("gain=%v", s.Gain)
	}
}

// TestPlaybackSourceNullAndMissing：数组 null → 空 slice；缺字段保持 nil/零值；
// 坏浮点可选字段落 nil 不连坐。
func TestPlaybackSourceNullAndMissing(t *testing.T) {
	var missing PlaybackSource
	if err := json.Unmarshal([]byte(`{}`), &missing); err != nil {
		t.Fatal(err)
	}
	if missing.URLs != nil || missing.BackupURLs != nil {
		t.Fatalf("缺失数组应保持 nil: %+v", missing)
	}
	if missing.FileSizeBytes != nil || missing.Loudness != nil {
		t.Fatalf("缺失可选字段应为 nil: %+v", missing)
	}

	var nulls PlaybackSource
	if err := json.Unmarshal([]byte(`{"urls":null,"backup_urls":null,
	        "file_size_bytes":null,"loudness":null,"peak":"nan","gain":{}}`), &nulls); err != nil {
		t.Fatal(err)
	}
	if nulls.URLs == nil || len(nulls.URLs) != 0 {
		t.Fatalf("urls=null 应为空 slice: %#v", nulls.URLs)
	}
	if nulls.BackupURLs == nil || len(nulls.BackupURLs) != 0 {
		t.Fatalf("backup_urls=null 应为空 slice: %#v", nulls.BackupURLs)
	}
	if nulls.FileSizeBytes != nil || nulls.Loudness != nil {
		t.Fatalf("null 可选字段应为 nil: %+v", nulls)
	}
	// "nan" 不是有限数、对象不是数字：可选浮点字段都落 nil。
	if nulls.Peak != nil || nulls.Gain != nil {
		t.Fatalf("坏浮点值应 nil: peak=%v gain=%v", nulls.Peak, nulls.Gain)
	}

	// 空数组保持非 nil。
	var empty PlaybackSource
	if err := json.Unmarshal([]byte(`{"urls":[],"backup_urls":[]}`), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.URLs == nil || len(empty.URLs) != 0 || empty.BackupURLs == nil || len(empty.BackupURLs) != 0 {
		t.Fatalf("空数组应为非 nil: %+v", empty)
	}
}

// TestPlaybackEnumsAndDefaults：枚举序数与默认 origin 页，api/playback 的
// tracker 映射依赖它们（song_url_auth.rs:10-35、:50-52）。
func TestPlaybackEnumsAndDefaults(t *testing.T) {
	if QualityStandard != 0 || QualityHigher != 1 || QualityFlac != 2 ||
		QualityHiRes != 3 || QualityViperTape != 4 || QualityViperClear != 5 ||
		QualityViperAtmos != 6 || QualityAutomatic != 7 {
		t.Fatalf("Quality 枚举序数与上游不一致: %v %v %v %v %v %v %v %v",
			QualityStandard, QualityHigher, QualityFlac, QualityHiRes,
			QualityViperTape, QualityViperClear, QualityViperAtmos, QualityAutomatic)
	}
	if EffectNone != 0 || EffectPiano != 1 || EffectVocal != 2 ||
		EffectAccompaniment != 3 || EffectSubwoofer != 4 || EffectAncient != 5 ||
		EffectSurnay != 6 || EffectDj != 7 {
		t.Fatalf("SoundEffect 枚举序数与上游不一致")
	}
	if DefaultOriginPage != "356753938,823673182,967485191" {
		t.Fatalf("DefaultOriginPage=%q", DefaultOriginPage)
	}
}

// TestPlaybackQueryShape：Query 是纯入参结构，不带 JSON 标签；这里钉住
// Authorization 可空与零值语义，避免 M3 误判。
func TestPlaybackQueryShape(t *testing.T) {
	q := Query{Hash: "8f19054f7ee833dcf695433c4c6815c9"}
	if q.OriginPage != "" || q.AlbumID != 0 || q.SongID != 0 ||
		q.Quality != QualityStandard || q.Effect != EffectNone || q.Authorization != nil {
		t.Fatalf("零值 Query 不符: %+v", q)
	}
	auth := "AUTH"
	q.Authorization = &auth
	if q.Authorization == nil || *q.Authorization != "AUTH" {
		t.Fatalf("authorization=%v", q.Authorization)
	}
}
