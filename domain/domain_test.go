package domain

import (
	"encoding/json"
	"math"
	"testing"
)

// SongSummary：数字字符串精确解码、文本 id 保留拼写、null 宽容。
func TestSongSummaryDecode(t *testing.T) {
	body := `{
		"id": 32144422,
		"hash": "1B56126A8A03924F1DD066259C095CBC",
		"title": "晴天",
		"artists": [{"id": 3520, "name": "周杰伦"}],
		"album_id": "28514219",
		"album_title": null,
		"duration_ms": "269000",
		"cover_url": "http://example.com/{size}.jpg",
		"privilege": 10,
		"unknown_neighbor": {"ignored": true}
	}`
	var song SongSummary
	if err := json.Unmarshal([]byte(body), &song); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if song.ID != "32144422" {
		t.Errorf("数字形态 id 应保留精确文本: %q", song.ID)
	}
	if song.DurationMS == nil || *song.DurationMS != 269000 {
		t.Errorf("duration_ms = %v", song.DurationMS)
	}
	if song.AlbumTitle != nil {
		t.Errorf("album_title null 应为 nil")
	}
	if len(song.Artists) != 1 || song.Artists[0].ID == nil || *song.Artists[0].ID != 3520 {
		t.Errorf("artists = %+v", song.Artists)
	}
	if song.Privilege == nil || *song.Privilege != 10 {
		t.Errorf("privilege = %v", song.Privilege)
	}

	// 文本 id 保留原始拼写（"00123" 不变成 "123"）
	var spelled SongSummary
	if err := json.Unmarshal([]byte(`{"id":"00123","hash":"h","title":"t","album_id":"+00123"}`), &spelled); err != nil {
		t.Fatal(err)
	}
	if spelled.ID != "00123" {
		t.Errorf("字符串 id 应原样保留: %q", spelled.ID)
	}
	if spelled.AlbumID != "+00123" {
		t.Errorf("album_id 应原样保留: %q", spelled.AlbumID)
	}

	// 列表 null/{} → 空
	for _, body := range []string{`{"artists":null}`, `{"artists":{}}`, `{}`} {
		var song SongSummary
		if err := json.Unmarshal([]byte(body), &song); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
}

// SearchSong 的 flatten（嵌入）与 0/1 → bool。
func TestSearchSongDecode(t *testing.T) {
	body := `{
		"audio_id": "110651",
		"id": "32100650",
		"hash": "A",
		"title": "song",
		"artists": [],
		"album_id": "1",
		"cover_url": "",
		"metadata": {
			"payment_type": 3,
			"failure_code": 0,
			"originality_code": 1,
			"rights": {"quality_map": {"attr0": "2134884468", "bits": "0"}},
			"resources": [
				{"quality": "320", "hash": "1B56126A8A03924F1DD066259C095CBC", "bit_rate_bps": 320000}
			]
		},
		"original": 1,
		"original_code": "5"
	}`
	var song SearchSong
	if err := json.Unmarshal([]byte(body), &song); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if song.ID != "32100650" {
		t.Errorf("嵌入 flatten 后 song.ID = %q", song.ID)
	}
	if song.AudioID == nil || *song.AudioID != 110651 {
		t.Errorf("audio_id = %v", song.AudioID)
	}
	if song.Metadata.PaymentType == nil || *song.Metadata.PaymentType != 3 {
		t.Errorf("payment_type = %v", song.Metadata.PaymentType)
	}
	if song.Metadata.Rights == nil || song.Metadata.Rights.QualityMap == nil ||
		song.Metadata.Rights.QualityMap.Attr0 == nil || *song.Metadata.Rights.QualityMap.Attr0 != 2134884468 {
		t.Errorf("rights.quality_map = %+v", song.Metadata.Rights)
	}
	if len(song.Metadata.Resources) != 1 || song.Metadata.Resources[0].BitRateBPS == nil {
		t.Errorf("resources = %+v", song.Metadata.Resources)
	}
	if song.Original == nil || !*song.Original {
		t.Errorf("original(0/1 语义) = %v", song.Original)
	}
	if song.OriginalCode == nil || *song.OriginalCode != 5 {
		t.Errorf("original_code = %v", song.OriginalCode)
	}
}

// Page[T]：数字字符串分页 + 大 total 精确。
func TestPageDecode(t *testing.T) {
	body := `{"page":"2","pagesize":30,"total":"18446744073709551615","items":[{"id":"32100650","hash":"h","title":"晴天","artists":[],"album_id":"1","cover_url":""}]}`
	var page Page[SearchSong]
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if page.Page == nil || *page.Page != 2 {
		t.Errorf("page = %v", page.Page)
	}
	if page.PageSize == nil || *page.PageSize != 30 {
		t.Errorf("pagesize = %v", page.PageSize)
	}
	if page.Total == nil || *page.Total != math.MaxUint64 {
		t.Errorf("total = %v", page.Total)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "32100650" {
		t.Errorf("items = %+v", page.Items)
	}
}

// PlaybackSource：tracker camel-case 已由 wire 层换名；这里验证 DTO 解码
// 纪律（0 值保留、null 缺省、float 字段）。
func TestPlaybackSourceDecode(t *testing.T) {
	body := `{
		"hash": "0123456789abcdef0123456789abcdef",
		"urls": ["http://a", "http://b"],
		"backup_urls": ["http://c"],
		"file_size_bytes": "3091245",
		"bit_rate_bps": 0,
		"duration_ms": "271000",
		"standard_duration_ms": "271151",
		"extension": "mp3",
		"file_name": "song",
		"file_head": 100,
		"loudness": "-12.34",
		"peak": 0.98,
		"gain": "7.5"
	}`
	var src PlaybackSource
	if err := json.Unmarshal([]byte(body), &src); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if len(src.URLs) != 2 || len(src.BackupURLs) != 1 {
		t.Errorf("urls = %v, backup = %v", src.URLs, src.BackupURLs)
	}
	if src.FileSizeBytes == nil || *src.FileSizeBytes != 3091245 {
		t.Errorf("file_size_bytes = %v", src.FileSizeBytes)
	}
	if src.BitRateBPS == nil || *src.BitRateBPS != 0 {
		t.Errorf("bit_rate_bps 应为 0 且非 nil（不合成）: %v", src.BitRateBPS)
	}
	if src.DurationMS == nil || *src.DurationMS != 271000 {
		t.Errorf("duration_ms = %v", src.DurationMS)
	}
	if src.StandardDurationMS == nil || *src.StandardDurationMS != 271151 {
		t.Errorf("standard_duration_ms = %v", src.StandardDurationMS)
	}
	if src.FileHead == nil || *src.FileHead != 100 {
		t.Errorf("file_head = %v", src.FileHead)
	}
	if src.Loudness == nil || *src.Loudness != -12.34 {
		t.Errorf("loudness = %v", src.Loudness)
	}
	if src.Peak == nil || *src.Peak != 0.98 {
		t.Errorf("peak = %v", src.Peak)
	}
	if src.Gain == nil || *src.Gain != 7.5 {
		t.Errorf("gain = %v", src.Gain)
	}
}

// 科学计数法版权位（privilege_lite.rs:66-78 向量）。
func TestQualityMapExactBitfields(t *testing.T) {
	var qm QualityMap
	body := `{"attr0":"2.8162962909184e+14","attr1":5.6298461514957e+14,"bits":"4095"}`
	if err := json.Unmarshal([]byte(body), &qm); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if qm.Attr0 == nil || *qm.Attr0 != 281629629091840 {
		t.Errorf("attr0 = %v", qm.Attr0)
	}
	if qm.Attr1 == nil || *qm.Attr1 != 562984615149570 {
		t.Errorf("attr1 = %v", qm.Attr1)
	}
}

// CatalogRights：classification 单条坏值不丢弃其余（契约 §5）。
func TestCatalogRightsTolerantClassification(t *testing.T) {
	body := `{
		"classification": {"known": "2", "other": {"future": true}},
		"copyright_attributes": "281629629091840",
		"ip_map": {"attr0": 2134884468, "bits": "0"},
		"voice_ad": {"start_ms": "5000", "hash": "h"}
	}`
	var rights CatalogRights
	if err := json.Unmarshal([]byte(body), &rights); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if rights.Classification == nil {
		t.Fatal("classification 应保留")
	}
	if entry, ok := (*rights.Classification)["known"]; !ok || entry == nil || *entry != 2 {
		t.Errorf(`classification["known"] = %v`, entry)
	}
	if entry, ok := (*rights.Classification)["other"]; !ok || entry != nil {
		t.Errorf(`classification["other"] 应为 nil 条目: %v`, entry)
	}
	if rights.CopyrightAttributes == nil || *rights.CopyrightAttributes != 281629629091840 {
		t.Errorf("copyright_attributes = %v", rights.CopyrightAttributes)
	}
	if rights.IPMap == nil || rights.IPMap.Attr0 == nil || *rights.IPMap.Attr0 != 2134884468 {
		t.Errorf("ip_map = %+v", rights.IPMap)
	}
	if rights.VoiceAd == nil || rights.VoiceAd.StartMS == nil || *rights.VoiceAd.StartMS != 5000 {
		t.Errorf("voice_ad = %+v", rights.VoiceAd)
	}
	// 整体 null → 零值
	var empty CatalogSongFacts
	if err := json.Unmarshal([]byte(`{"rights": null, "resources": null}`), &empty); err != nil {
		t.Fatalf("null rights 不应失败: %v", err)
	}
	if empty.Rights != nil || len(empty.Resources) != 0 {
		t.Errorf("CatalogSongFacts = %+v", empty)
	}
}

// SongMetadata：未建模扩展保留原始 JSON；列表 null → 空。
func TestSongMetadataDecode(t *testing.T) {
	body := `{
		"audio_id": "110651",
		"album_audio_remark": "",
		"source_file_name": "a.mp3",
		"related_goods_extension": {"big": 2.8162962909184e+14},
		"provider_extension": null,
		"rights": {},
		"resources": null,
		"videos": {},
		"tags": [],
		"ip_tags": null,
		"recommendation": {"headline": "h", "detail": "d", "curator": {"id": 1, "name": "n", "avatar_url": ""}},
		"ranking": null,
		"artists": [{"id": 1, "name": "a"}],
		"related_versions": [{"album_audio_id": "1", "remark": ""}]
	}`
	var meta SongMetadata
	if err := json.Unmarshal([]byte(body), &meta); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if string(meta.RelatedGoodsExtension) != `{"big":2.8162962909184e+14}` {
		t.Errorf("related_goods_extension = %s", meta.RelatedGoodsExtension)
	}
	if meta.ProviderExtension != nil {
		t.Errorf("provider_extension null 应为 nil: %s", meta.ProviderExtension)
	}
	if len(meta.Resources) != 0 || len(meta.Videos) != 0 || len(meta.IPTags) != 0 {
		t.Errorf("null/{} 列表应归一为空")
	}
	if meta.Recommendation.Curator == nil || meta.Recommendation.Curator.ID == nil || *meta.Recommendation.Curator.ID != 1 {
		t.Errorf("curator = %+v", meta.Recommendation)
	}
	if len(meta.RelatedVersions) != 1 || meta.RelatedVersions[0].AlbumAudioID != "1" {
		t.Errorf("related_versions = %+v", meta.RelatedVersions)
	}
}

// CloudTrackChange：Option<Vec<T>> → 指针 slice（null → nil，坏元素整体 nil）。
func TestCloudTrackChangeDecode(t *testing.T) {
	var okChange CloudTrackChange
	if err := json.Unmarshal([]byte(`{"outcomes":[{"position":"1","file_id":9}],"replaced_file_ids":[null,"5"]}`), &okChange); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if okChange.Outcomes == nil || len(*okChange.Outcomes) != 1 || (*okChange.Outcomes)[0].Position == nil {
		t.Errorf("outcomes = %+v", okChange.Outcomes)
	}
	if okChange.ReplacedFileIDs == nil || len(*okChange.ReplacedFileIDs) != 2 || (*okChange.ReplacedFileIDs)[0] != nil || *(*okChange.ReplacedFileIDs)[1] != 5 {
		t.Errorf("replaced_file_ids = %v", okChange.ReplacedFileIDs)
	}

	// Option<Vec>：任何坏元素 → 整体 nil，不失败
	var tolerant CloudTrackChange
	if err := json.Unmarshal([]byte(`{"outcomes":[{"position":{}}]}`), &tolerant); err != nil {
		t.Fatalf("Option<Vec> 坏元素不应失败: %v", err)
	}
	if tolerant.Outcomes != nil {
		t.Errorf("坏元素应使 outcomes 整体为 nil: %+v", tolerant.Outcomes)
	}
}

// LibraryPlaylistChange / VerificationConfiguration / QrLoginStatus 快速覆盖。
func TestIdentityAndLibraryDecode(t *testing.T) {
	var change LibraryPlaylistChange
	if err := json.Unmarshal([]byte(`{"user_id":123,"resource_code":-5}`), &change); err != nil {
		t.Fatal(err)
	}
	if change.UserID == nil || *change.UserID != 123 || change.ResourceCode == nil || *change.ResourceCode != -5 {
		t.Errorf("LibraryPlaylistChange = %+v", change)
	}

	var cfg VerificationConfiguration
	if err := json.Unmarshal([]byte(`{"provider":"p","vendor":"v","app_id":"1005","display_message":"","verification_type":1,"available_types":[1,2],"partner_status":{"a":-1}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.PartnerStatus["a"] != -1 {
		t.Errorf("partner_status = %v", cfg.PartnerStatus)
	}

	var status QrLoginStatus
	if err := json.Unmarshal([]byte(`{"state":"authorized","authorization":{"user_id":7,"token":"t","nickname":"n","avatar_url":""}}`), &status); err != nil {
		t.Fatal(err)
	}
	if status.State != QrStateAuthorized || status.Authorization == nil || status.Authorization.UserID != 7 {
		t.Errorf("QrLoginStatus = %+v", status)
	}
}

func TestCoverURLHelper(t *testing.T) {
	if got := CoverURL("http://example.com/{size}.jpg"); got != "http://example.com/240.jpg" {
		t.Errorf("CoverURL = %q", got)
	}
	if got := CoverURL("plain"); got != "plain" {
		t.Errorf("无模板应原样: %q", got)
	}
}

func TestPreviewRangeIsEmpty(t *testing.T) {
	var empty *PreviewRange
	if !empty.IsEmpty() {
		t.Error("nil 预览应为空")
	}
	var full PreviewRange
	if !full.IsEmpty() {
		t.Error("零值预览应为空")
	}
	start := uint64(1)
	full.StartByte = &start
	if full.IsEmpty() {
		t.Error("有起点不应为空")
	}
}
