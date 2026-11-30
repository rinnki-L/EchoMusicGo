package domain

import (
	"encoding/json"
	"testing"
)

// 样本形状对齐上游 domain/discovery.rs:6-171 的 Serialize 输出，取值参照
// api/top_song/convert_test.go 与 api/discoverycards/convert_test.go 的真机样本
// （trans_param/cpy_attr0 的 u64::MAX、{size} 封面模板、sizable_avatar 等）。

// TestDiscoverySongFlatten：DiscoverySong 同样用嵌入表达 flatten，
// 歌曲行与 metadata 平铺。
func TestDiscoverySongFlatten(t *testing.T) {
	raw := `{"id":"100","hash":"MAIN","title":"歌","artists":[{"id":5,"name":"歌手"}],
	         "album_id":"ALB","album_title":"专辑","duration_ms":265000,
	         "cover_url":"https://img/240/c.jpg","privilege":8,
	         "metadata":{"audio_id":"7","language":"普通话","payment_type":2,
	                     "failure_code":3,"originality_code":1,
	                     "rights":{"copyright_attributes":"18446744073709551615",
	                               "cover_url":"https://img/240/r.jpg"}}}`
	var d DiscoverySong
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	if d.ID != "100" || d.Title != "歌" || d.DurationMS == nil || *d.DurationMS != 265000 {
		t.Fatalf("平铺 SongSummary 未解出: %+v", d.SongSummary)
	}
	m := d.Metadata
	if m.AudioID == nil || *m.AudioID != 7 || m.Language == nil || *m.Language != "普通话" {
		t.Fatalf("metadata=%+v", m)
	}
	if m.Rights.CopyrightAttributes == nil || *m.Rights.CopyrightAttributes != 18446744073709551615 {
		t.Fatalf("rights.copyright_attributes=%v", m.Rights.CopyrightAttributes)
	}
	if m.Rights.CoverURL == nil || *m.Rights.CoverURL != "https://img/240/r.jpg" {
		t.Fatalf("rights.cover_url=%v", m.Rights.CoverURL)
	}
}

// TestSongMetadataOptionalFields：metadata 里大量 Option 字段，逐个覆盖
// null、缺失、数字字符串与布尔 0/1。
func TestSongMetadataOptionalFields(t *testing.T) {
	raw := `{"audio_id":null,"original_title":null,"official_title":"官方名",
	         "title_suffix":" (Live)","album_audio_remark":"备注",
	         "source_file_name":"f.mp3","language":null,"published_at":"2020-01-01",
	         "publication_code":"1","originality_code":0,
	         "has_accompaniment":1,"accompaniment_code":1,
	         "related_goods_extension":{"a":1},"provider_extension":null,
	         "payment_type":2,"failure_code":3,"old_copyright_code":null}`
	var m SongMetadata
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	if m.AudioID != nil || m.OriginalTitle != nil || m.Language != nil || m.OldCopyrightCode != nil {
		t.Fatalf("null 可选字段应为 nil: %+v", m)
	}
	if m.OfficialTitle == nil || *m.OfficialTitle != "官方名" ||
		m.TitleSuffix == nil || *m.TitleSuffix != " (Live)" {
		t.Fatalf("文本可选字段=%+v", m)
	}
	// 空串 suffix 仍是 Some("")（top_song 的 titleSuffix 语义），这里只验
	// 非空样本；空串的 Some 语义在 api/top_song 已覆盖。
	if m.PublishedAt == nil || *m.PublishedAt != "2020-01-01" {
		t.Fatalf("published_at=%v", m.PublishedAt)
	}
	if m.PublicationCode == nil || *m.PublicationCode != 1 ||
		m.OriginalityCode == nil || *m.OriginalityCode != 0 {
		t.Fatalf("code 字段=%+v", m)
	}
	if m.HasAccompaniment == nil || !*m.HasAccompaniment ||
		m.AccompanimentCode == nil || *m.AccompanimentCode != 1 {
		t.Fatalf("accompaniment=%+v", m)
	}
	if string(m.RelatedGoodsExtension) != `{"a":1}` || m.ProviderExtension != nil {
		t.Fatalf("extension raw=%s / %s", m.RelatedGoodsExtension, m.ProviderExtension)
	}
	if m.PaymentType == nil || *m.PaymentType != 2 || m.FailureCode == nil || *m.FailureCode != 3 {
		t.Fatalf("payment/failure=%+v", m)
	}
}

// TestCatalogRightsDecode：分类 map 单条坏值 → nil 条目，其余保留；
// ip_map.attr0 支持科学计数法；quality_map.bits 保留文本。
func TestCatalogRightsDecode(t *testing.T) {
	raw := `{"quality_map":{"attr0":"18446744073709551615","attr1":null,"bits":"0110"},
	         "classification":{"128":"1","320":"bad","flac":null,"ape":"3"},
	         "ip_map":{"attr0":"2.8162962909184e+14","bits":"x"},
	         "copyright_attributes":"18446744073709551615",
	         "copyright_scope":"s","copyright_grade":1,"copyright_level":2,
	         "display_code":"3","display_rate":4,"payment_template":5,
	         "blocked_applications":null,"originality_code":1,"advance_code":2,
	         "preview":{"start_byte":"1","end_byte":null,"start_ms":2,"end_ms":null,
	                    "offset_hash":"h","file_type":1,"clip_hash":"c"},
	         "multitrack_hash":"m","cover_url":"https://img/240/r.jpg",
	         "audio_privilege":1,"free_for_ad":0,"free_limited":null,
	         "voice_ad":{"start_ms":1,"size_bytes":2,"hash":"h"}}`
	var r CatalogRights
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	if r.QualityMap == nil || r.QualityMap.Attr0 == nil || *r.QualityMap.Attr0 != 18446744073709551615 {
		t.Fatalf("quality_map=%+v", r.QualityMap)
	}
	if r.QualityMap.Attr1 != nil || r.QualityMap.Bits == nil || *r.QualityMap.Bits != "0110" {
		t.Fatalf("quality_map attr1/bits=%+v", r.QualityMap)
	}
	if r.Classification == nil {
		t.Fatal("classification 不应为 nil")
	}
	class := *r.Classification
	if class["128"] == nil || *class["128"] != 1 || class["ape"] == nil || *class["ape"] != 3 {
		t.Fatalf("classification 好条目丢失: %+v", class)
	}
	// 单条坏值（"bad"）与 null → nil 条目，其余保留。
	if v, ok := class["320"]; !ok || v != nil {
		t.Fatalf("classification[320] 应为 nil 条目: %v (present=%v)", v, ok)
	}
	if v, ok := class["flac"]; !ok || v != nil {
		t.Fatalf("classification[flac] 应为 nil 条目: %v (present=%v)", v, ok)
	}
	if r.IPMap == nil || r.IPMap.Attr0 == nil || *r.IPMap.Attr0 != 281629629091840 {
		t.Fatalf("ip_map.attr0=%+v，科学计数法应精确解码", r.IPMap)
	}
	if r.CopyrightAttributes == nil || *r.CopyrightAttributes != 18446744073709551615 ||
		r.DisplayCode == nil || *r.DisplayCode != 3 {
		t.Fatalf("attributes/display_code=%+v", r)
	}
	if r.BlockedApplications != nil || r.FreeLimited != nil {
		t.Fatalf("null 可选字段应为 nil: %+v", r)
	}
	if r.Preview == nil || r.Preview.IsEmpty() {
		t.Fatalf("preview=%+v 不应为空", r.Preview)
	}
	if r.Preview.StartByte == nil || *r.Preview.StartByte != 1 ||
		r.Preview.EndByte != nil || r.Preview.FileType == nil || *r.Preview.FileType != 1 {
		t.Fatalf("preview=%+v", r.Preview)
	}
	if r.VoiceAd == nil || r.VoiceAd.StartMS == nil || *r.VoiceAd.StartMS != 1 ||
		r.VoiceAd.Hash == nil || *r.VoiceAd.Hash != "h" {
		t.Fatalf("voice_ad=%+v", r.VoiceAd)
	}
}

// TestPreviewRangeIsEmpty 对齐 privilege_lite.rs:131-141。
func TestPreviewRangeIsEmpty(t *testing.T) {
	if !(*PreviewRange)(nil).IsEmpty() {
		t.Error("nil 指针应视为空")
	}
	if !(&PreviewRange{}).IsEmpty() {
		t.Error("零值应视为空")
	}
	if (&PreviewRange{EndMS: new(uint64)}).IsEmpty() {
		t.Error("任一字段存在就不算空")
	}
	if (&PreviewRange{ClipHash: new(string)}).IsEmpty() {
		t.Error("clip_hash 存在就不算空")
	}
}

// TestAudioResourceAndCatalogFacts：列表字段 null/{} → 空 slice。
func TestAudioResourceAndCatalogFacts(t *testing.T) {
	raw := `{"payment_type":"2","failure_code":3,"old_copyright_code":null,
	         "originality_code":1,"rights":null,"resources":null}`
	var f CatalogSongFacts
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatal(err)
	}
	if f.Resources == nil || len(f.Resources) != 0 {
		t.Fatalf("resources=null 应为空 slice: %#v", f.Resources)
	}
	if f.Rights != nil {
		t.Fatalf("rights=null 应为 nil: %+v", f.Rights)
	}
	if f.PaymentType == nil || *f.PaymentType != 2 || f.OriginalityCode == nil || *f.OriginalityCode != 1 {
		t.Fatalf("facts=%+v", f)
	}

	var res AudioResource
	raw = `{"quality":"flac","hash":"HFLAC","size_bytes":"1000","duration_ms":265000,
	        "bit_rate_bps":"900000","extension":"flac","privilege":7,
	        "payment_type":2,"failure_code":3,"download_status":null}`
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		t.Fatal(err)
	}
	if res.Quality != "flac" || res.Hash == nil || *res.Hash != "HFLAC" ||
		res.SizeBytes == nil || *res.SizeBytes != 1000 ||
		res.BitRateBPS == nil || *res.BitRateBPS != 900000 ||
		res.Extension == nil || *res.Extension != "flac" || res.DownloadStatus != nil {
		t.Fatalf("resource=%+v", res)
	}

	var empty CatalogSongFacts
	if err := json.Unmarshal([]byte(`{"resources":{},"rights":{}}`), &empty); err != nil {
		t.Fatal(err)
	}
	// 空对象集合 → 空 slice；空对象结构体仍是「存在」，故 rights 非 nil。
	if empty.Resources == nil || len(empty.Resources) != 0 {
		t.Fatalf("resources={} 应为空 slice: %#v", empty.Resources)
	}
	if empty.Rights == nil || empty.Rights.QualityMap != nil {
		t.Fatalf("rights={} 应为非 nil 零值结构: %+v", empty.Rights)
	}
}

// TestDiscoveryCollections：videos/tags/ip_tags/artists/related_versions 与
// recommendation/ranking 的可空与文本字段。
func TestDiscoveryCollections(t *testing.T) {
	raw := `{"videos":[{"id":"11","hash":"VH","kind":3,"track":"3",
	                     "duration_ms":1000,"size_bytes":2000}],
	         "tags":[{"id":"t1","name":"流行","parent_id":"p1"}],
	         "ip_tags":[],
	         "artists":[{"id":5,"name":"周杰伦","avatar_url":"https://img/240/a.jpg",
	                     "publication_code":1}],
	         "related_versions":[{"album_audio_id":"7","remark":"版本","kind":2}],
	         "recommendation":{"headline":"推荐","detail":"细节","rank_label":"No.1",
	                           "curator":{"id":5,"name":"编辑","avatar_url":"a"},
	                           "artwork_url":null},
	         "ranking":{"rank_id":"r1","issue":"i1","rank_cid":5,"position":-1,
	                    "previous_position":null,"original_position":2,
	                    "previous_original_position":3,"change":-1,
	                    "published_at":"2026-01-01"}}`
	var m SongMetadata
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Videos) != 1 || m.Videos[0].ID == nil || *m.Videos[0].ID != "11" ||
		m.Videos[0].Track == nil || *m.Videos[0].Track != "3" ||
		m.Videos[0].Kind == nil || *m.Videos[0].Kind != 3 {
		t.Fatalf("videos=%+v", m.Videos)
	}
	if len(m.Tags) != 1 || m.Tags[0].Name == nil || *m.Tags[0].Name != "流行" {
		t.Fatalf("tags=%+v", m.Tags)
	}
	if m.IPTags == nil || len(m.IPTags) != 0 {
		t.Fatalf("ip_tags 空数组应为非 nil: %#v", m.IPTags)
	}
	if len(m.Artists) != 1 || m.Artists[0].ID == nil || *m.Artists[0].ID != 5 {
		t.Fatalf("artists=%+v", m.Artists)
	}
	if len(m.RelatedVersions) != 1 || m.RelatedVersions[0].AlbumAudioID != "7" ||
		m.RelatedVersions[0].Kind == nil || *m.RelatedVersions[0].Kind != 2 {
		t.Fatalf("related=%+v", m.RelatedVersions)
	}
	rec := m.Recommendation
	if rec.Headline != "推荐" || rec.Detail != "细节" ||
		rec.RankLabel == nil || *rec.RankLabel != "No.1" {
		t.Fatalf("recommendation=%+v", rec)
	}
	if rec.Curator == nil || rec.Curator.Name != "编辑" || rec.ArtworkURL != nil {
		t.Fatalf("curator=%+v", rec.Curator)
	}
	if m.Ranking == nil || m.Ranking.RankID != "r1" || m.Ranking.Issue != "i1" ||
		m.Ranking.Position == nil || *m.Ranking.Position != -1 ||
		m.Ranking.PreviousPosition != nil || m.Ranking.Change == nil || *m.Ranking.Change != -1 {
		t.Fatalf("ranking=%+v", m.Ranking)
	}

	// 序列化时 curator/artwork_url 省略空值（omitempty，discovery.rs:104-113）。
	encoded, err := json.Marshal(RecommendationText{Headline: "h", Detail: "d"})
	if err != nil {
		t.Fatal(err)
	}
	var shape map[string]any
	if err := json.Unmarshal(encoded, &shape); err != nil {
		t.Fatal(err)
	}
	if _, ok := shape["curator"]; ok {
		t.Fatalf("空 curator 不应序列化: %s", encoded)
	}
	if _, ok := shape["artwork_url"]; ok {
		t.Fatalf("空 artwork_url 不应序列化: %s", encoded)
	}
}

// TestEncodedMapAndQualityMap：attr0 精确整数，bits 文本。
func TestEncodedMapAndQualityMap(t *testing.T) {
	var e EncodedMap
	if err := json.Unmarshal([]byte(`{"attr0":"123","bits":"abc"}`), &e); err != nil {
		t.Fatal(err)
	}
	if e.Attr0 == nil || *e.Attr0 != 123 || e.Bits == nil || *e.Bits != "abc" {
		t.Fatalf("encoded=%+v", e)
	}

	var q QualityMap
	if err := json.Unmarshal([]byte(`{"attr0":null,"attr1":"7","bits":null}`), &q); err != nil {
		t.Fatal(err)
	}
	if q.Attr0 != nil || q.Attr1 == nil || *q.Attr1 != 7 || q.Bits != nil {
		t.Fatalf("quality=%+v", q)
	}
}
