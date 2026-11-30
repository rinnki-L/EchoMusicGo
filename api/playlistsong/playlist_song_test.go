package playlistsong

import (
	"strings"
	"testing"

	"probe/apierr"
)

func strPtr(s string) *string { return &s }
func u64Ptr(v uint64) *uint64 { return &v }
func u32Ptr(v uint32) *uint32 { return &v }

func TestDisplayTitle(t *testing.T) {
	cases := []struct{ name, want string }{
		{"周杰伦 - 晴天.mp3", "晴天"},
		{"周杰伦 - 晴天 - Live.flac", "晴天 - Live"}, // 只切第一个 " - "
		{"晴天.MP3", "晴天"},                      // 大小写不敏感
		{"晴天", "晴天"},
		{"", ""},
		{" - 晴天.mp3", "晴天"},
		{"A - B.MP3.backup", "B.MP3.backup"}, // 只剥已知扩展名
		{"A - B.ogg", "B.ogg"},               // ogg 不在列表
		{"A - B.wav", "B"},
		{"A - B.aac", "B"},
		{"A - B.m4a", "B"},
		{"A - B.ape", "B"},
	}
	for _, c := range cases {
		if got := DisplayTitle(c.name, nil); got != c.want {
			t.Errorf("DisplayTitle(%q)=%q want %q", c.name, got, c.want)
		}
	}
}

func TestDisplayArtists(t *testing.T) {
	named := []Singer{{ID: u64Ptr(1), Name: "周杰伦"}}
	cases := []struct {
		name    string
		file    string
		artists []Singer
		wantID  *uint64
		want    string
	}{
		{"有歌手名 → 用歌手", "A - B.mp3", named, u64Ptr(1), "周杰伦"},
		{"歌手名空白 → 从文件名推断", "周杰伦 - 晴天.mp3", []Singer{{Name: "  "}}, nil, "周杰伦"},
		{"无歌手 → 从文件名推断", "周杰伦 - 晴天.mp3", nil, nil, "周杰伦"},
		{"无分隔符 → 无歌手", "晴天.mp3", nil, nil, ""},
		{"分隔符前空白 → 无歌手", "  - 晴天.mp3", nil, nil, ""},
	}
	for _, c := range cases {
		got := DisplayArtists(c.file, c.artists)
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%s: artists=%+v，期望空", c.name, got)
			}
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s: artists=%+v", c.name, got)
			continue
		}
		if got[0].Name != c.want {
			t.Errorf("%s: name=%q want %q", c.name, got[0].Name, c.want)
		}
		if !equalU64(got[0].ID, c.wantID) {
			t.Errorf("%s: id=%v want %v", c.name, got[0].ID, c.wantID)
		}
	}
	// 多个有名字的歌手全部保留。
	multi := DisplayArtists("A - B", []Singer{{ID: u64Ptr(1), Name: "a"}, {ID: u64Ptr(2), Name: "b"}})
	if len(multi) != 2 || multi[1].Name != "b" {
		t.Fatalf("multi=%+v", multi)
	}
}

func TestFromParts(t *testing.T) {
	s := FromParts(u64Ptr(1), "n", strPtr("a.jpg"), u32Ptr(2))
	if s.ID == nil || *s.ID != 1 || s.Name != "n" || s.Avatar == nil || *s.Avatar != "a.jpg" || s.Publish == nil || *s.Publish != 2 {
		t.Fatalf("FromParts=%+v", s)
	}
	zero := FromParts(nil, "", nil, nil)
	if zero.ID != nil || zero.Avatar != nil || zero.Publish != nil || zero.Name != "" {
		t.Fatalf("nil 入参不应发明值: %+v", zero)
	}
}

func TestConvertEmptyFacts(t *testing.T) {
	meta, err := Facts{}.Convert("HASH", "文件.mp3", nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if meta.SourceFileName != "文件.mp3" {
		t.Errorf("source_file_name=%q", meta.SourceFileName)
	}
	if meta.Rights != nil {
		t.Errorf("无 trans_param 时 rights 应为 nil: %+v", meta.Rights)
	}
	if meta.Resources == nil || len(meta.Resources) != 0 {
		t.Errorf("resources 应为空 slice: %+v", meta.Resources)
	}
	if meta.Videos == nil || len(meta.Videos) != 0 {
		t.Errorf("videos 应为空 slice: %+v", meta.Videos)
	}
	if meta.Artists == nil || len(meta.Artists) != 0 {
		t.Errorf("artists 应为空 slice: %+v", meta.Artists)
	}
	if meta.RelatedResources == nil || len(meta.RelatedResources) != 0 {
		t.Errorf("related_resources 应为空 slice: %+v", meta.RelatedResources)
	}
	if meta.Downloads == nil || len(meta.Downloads) != 0 {
		t.Errorf("downloads 应为空 slice: %+v", meta.Downloads)
	}
	if meta.HasAccompaniment != nil || meta.AudioID != nil || meta.Language != nil || meta.TitleSuffix != nil {
		t.Errorf("缺失可选字段应为 nil: %+v", meta)
	}
}

func TestConvertRelatedResourcesAndDownloads(t *testing.T) {
	related := []RelatedResource{
		{Hash: "BASE", Size: u64Ptr(1000), Bitrate: u64Ptr(320), Privilege: u32Ptr(8), Level: u32Ptr(4)},
		{Hash: "OTHER", Size: u64Ptr(2000), Bitrate: u64Ptr(999), Level: u32Ptr(5)},
		{Hash: "LV2", Level: u32Ptr(2)},
		{Hash: "LV6", Level: u32Ptr(6)},
		{Hash: "LV7", Level: u32Ptr(7)},
		{Hash: "LVX", Level: u32Ptr(9)},
		{Hash: "LVNIL"},
	}
	downloads := []Download{
		{Hash: "BASE", Status: u32Ptr(1), PayType: u32Ptr(3), FailProcess: u32Ptr(4)},
		{Hash: "OTHER", Status: u32Ptr(0)},
	}
	meta, err := Facts{ExtName: strPtr("mp3")}.Convert(
		"BASE", "文件.mp3", u64Ptr(269000), nil, related, downloads, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// related 6 条 + 1 条基资源（因 extname 存在）。
	if len(meta.Resources) != len(related)+1 {
		t.Fatalf("resources=%d want %d: %+v", len(meta.Resources), len(related)+1, meta.Resources)
	}
	byHash := map[string]int{}
	for i, r := range meta.Resources {
		if r.Hash == nil {
			continue
		}
		// 同一 hash 可能出现两次（related 条目 + 基资源）；related 在前。
		if _, seen := byHash[*r.Hash]; !seen {
			byHash[*r.Hash] = i
		}
	}
	base := meta.Resources[byHash["BASE"]]
	if base.Quality != "320" {
		t.Errorf("level=4 → quality 320，得到 %q", base.Quality)
	}
	if base.DurationMS == nil || *base.DurationMS != 269000 {
		t.Errorf("匹配 hash 时 duration 应填入: %v", base.DurationMS)
	}
	if base.Extension == nil || *base.Extension != "mp3" {
		t.Errorf("匹配 hash 时 extension 应取 extname: %v", base.Extension)
	}
	if base.BitRateBPS == nil || *base.BitRateBPS != 320000 {
		t.Errorf("bitrate kbps→bps: %v", base.BitRateBPS)
	}
	if base.DownloadStatus == nil || *base.DownloadStatus != 1 {
		t.Errorf("download_status=%v", base.DownloadStatus)
	}
	other := meta.Resources[byHash["OTHER"]]
	if other.DurationMS != nil {
		t.Errorf("非匹配 hash 的 duration 应为 nil: %v", other.DurationMS)
	}
	if other.Extension != nil {
		t.Errorf("非匹配 hash 的 extension 应为 nil: %v", other.Extension)
	}
	if other.Quality != "flac" {
		t.Errorf("level=5 → flac，得到 %q", other.Quality)
	}
	// 音质映射。
	for hash, want := range map[string]string{
		"LV2": "128", "LV6": "high", "LV7": "level_7", "LVX": "unspecified", "LVNIL": "unspecified",
	} {
		if got := meta.Resources[byHash[hash]].Quality; got != want {
			t.Errorf("%s quality=%q want %q", hash, got, want)
		}
	}
	// 基资源追加在 related 之后，hash 同为入参 hash（所以 BASE 出现两次）。
	baseCount := 0
	for _, r := range meta.Resources {
		if r.Hash != nil && *r.Hash == "BASE" {
			baseCount++
		}
	}
	if baseCount != 2 {
		t.Fatalf("BASE 应出现两次（related + 基资源），实际 %d: %+v", baseCount, meta.Resources)
	}
	last := meta.Resources[len(meta.Resources)-1]
	if last.Hash == nil || *last.Hash != "BASE" {
		t.Fatalf("基资源应在末尾: %+v", last)
	}
	// 基资源：quality 取 bitrate 文本（无 bitrate 时 unspecified）。
	if last.Quality != "unspecified" {
		t.Errorf("无 bitrate 时基资源 quality=%q", last.Quality)
	}
	if last.Hash == nil || *last.Hash != "BASE" {
		t.Errorf("基资源 hash=%v", last.Hash)
	}
}

func TestConvertBaseResourceQualityFromBitrate(t *testing.T) {
	meta, err := Facts{Bitrate: u64Ptr(128), Size: u64Ptr(4000000)}.Convert(
		"H", "t", u64Ptr(1000), nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Resources) != 1 {
		t.Fatalf("resources=%+v", meta.Resources)
	}
	r := meta.Resources[0]
	if r.Quality != "128" {
		t.Errorf("quality=%q（bitrate 文本）", r.Quality)
	}
	if r.BitRateBPS == nil || *r.BitRateBPS != 128000 {
		t.Errorf("bit_rate_bps=%v", r.BitRateBPS)
	}
	if r.SizeBytes == nil || *r.SizeBytes != 4000000 {
		t.Errorf("size=%v", r.SizeBytes)
	}
	if r.DurationMS == nil || *r.DurationMS != 1000 {
		t.Errorf("duration=%v", r.DurationMS)
	}
}

func TestConvertBitrateOverflow(t *testing.T) {
	_, err := Facts{Bitrate: u64Ptr(^uint64(0))}.Convert(
		"H", "t", nil, nil, nil, nil, nil, nil, nil, nil)
	if err == nil {
		t.Fatal("bitrate*1000 溢出应失败")
	}
	if err.Kind != apierr.KindNumericOverflow {
		t.Fatalf("err=%v，期望 numeric_overflow", err)
	}
}

func TestConvertVideos(t *testing.T) {
	cases := []struct {
		name  string
		facts Facts
		want  bool
		hash  string
		track string
	}{
		{"mvhash", Facts{MVHash: strPtr("mv")}, true, "mv", ""},
		{"mvtype", Facts{MVType: u32Ptr(2)}, true, "", ""},
		{"mvtrack", Facts{MVTrack: u32Ptr(3)}, true, "", "3"},
		{"都缺", Facts{}, false, "", ""},
	}
	for _, c := range cases {
		meta, err := c.facts.Convert("H", "t", nil, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !c.want {
			if len(meta.Videos) != 0 {
				t.Errorf("%s: videos=%+v", c.name, meta.Videos)
			}
			continue
		}
		if len(meta.Videos) != 1 {
			t.Fatalf("%s: videos=%+v", c.name, meta.Videos)
		}
		v := meta.Videos[0]
		hash := ""
		if v.Hash != nil {
			hash = *v.Hash
		}
		track := ""
		if v.Track != nil {
			track = *v.Track
		}
		if hash != c.hash || track != c.track {
			t.Errorf("%s: video=%+v", c.name, v)
		}
	}
}

func TestConvertArtistsAndMetadataFields(t *testing.T) {
	artists := []Singer{
		{ID: u64Ptr(1), Name: "周杰伦", Avatar: strPtr("https://a/{size}.jpg"), Publish: u32Ptr(2)},
		{Name: "无名"},
	}
	facts := Facts{
		AudioID:     u64Ptr(99),
		Language:    strPtr("国语"),
		PublishDate: strPtr("2003-07-31"),
		MediaOldCpy: u32Ptr(1),
		Remark:      strPtr("备注"),
		TagMap:      &map[string]*uint64{"pop": u64Ptr(1)},
	}
	meta, err := facts.Convert("H", "周杰伦 - 晴天.mp3", nil, artists, nil, nil, nil, nil, u32Ptr(7), u32Ptr(1))
	if err != nil {
		t.Fatal(err)
	}
	if meta.AudioID == nil || *meta.AudioID != 99 {
		t.Errorf("audio_id=%v", meta.AudioID)
	}
	if meta.Language == nil || *meta.Language != "国语" {
		t.Errorf("language=%v", meta.Language)
	}
	if meta.PublishedAt == nil || *meta.PublishedAt != "2003-07-31" {
		t.Errorf("published_at=%v", meta.PublishedAt)
	}
	if meta.AlbumAudioRemark == nil || *meta.AlbumAudioRemark != "备注" {
		t.Errorf("remark=%v", meta.AlbumAudioRemark)
	}
	if meta.OldCopyrightCode == nil || *meta.OldCopyrightCode != 1 {
		t.Errorf("old_copyright_code=%v", meta.OldCopyrightCode)
	}
	if meta.PublicationCode == nil || *meta.PublicationCode != 7 {
		t.Errorf("publication_code=%v", meta.PublicationCode)
	}
	if meta.HasAccompaniment == nil || !*meta.HasAccompaniment {
		t.Errorf("has_accompaniment=%v", meta.HasAccompaniment)
	}
	if meta.AccompanimentCode == nil || *meta.AccompanimentCode != 1 {
		t.Errorf("accompaniment_code=%v", meta.AccompanimentCode)
	}
	if meta.GenreMap == nil || len(*meta.GenreMap) != 1 {
		t.Errorf("genre_map=%v", meta.GenreMap)
	}
	if len(meta.Artists) != 2 {
		t.Fatalf("artists=%+v", meta.Artists)
	}
	if meta.Artists[0].AvatarURL == nil || *meta.Artists[0].AvatarURL != "https://a/240.jpg" {
		t.Errorf("artist avatar 未做 {size} 替换: %v", meta.Artists[0].AvatarURL)
	}
	if meta.Artists[0].PublicationCode == nil || *meta.Artists[0].PublicationCode != 2 {
		t.Errorf("publication_code=%v", meta.Artists[0].PublicationCode)
	}
	if meta.Artists[1].AvatarURL != nil || meta.Artists[1].ID != nil {
		t.Errorf("nil 头像/ID 不应发明值: %+v", meta.Artists[1])
	}
	// 有歌手名时不从文件名推断。
	if meta.FilenameArtistName != nil {
		t.Errorf("filename_artist_name=%v，有歌手名时应为 nil", meta.FilenameArtistName)
	}
}

func TestConvertAccompanimentBoolean(t *testing.T) {
	// 0→false，1→true，其它→nil（numeric::boolean）。
	for _, c := range []struct {
		value *uint32
		want  *bool
	}{
		{u32Ptr(0), boolPtr(false)},
		{u32Ptr(1), boolPtr(true)},
		{u32Ptr(2), nil},
		{nil, nil},
	} {
		meta, err := Facts{}.Convert("H", "t", nil, nil, nil, nil, nil, nil, nil, c.value)
		if err != nil {
			t.Fatal(err)
		}
		if !equalBool(meta.HasAccompaniment, c.want) {
			t.Errorf("accompaniment=%v → %v want %v", c.value, meta.HasAccompaniment, c.want)
		}
	}
}

// 上游 playlistsong.rs:286-307：Metadata 级 payment/failure 是
// `payment.or_else(download)`（显式入参优先）。当前 Go 实现
// paymentOf(download, payment) 反过来让 download 优先——这是生产代码与
// 上游的差异，已写入任务报告；本测试钉住当前行为，避免无意改动。
func TestConvertPaymentPrecedenceDocumentsDeviation(t *testing.T) {
	downloads := []Download{{Hash: "H", PayType: u32Ptr(3), FailProcess: u32Ptr(4)}}
	meta, err := Facts{}.Convert("H", "t", nil, nil, nil, downloads, u32Ptr(9), u32Ptr(8), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if meta.PaymentType == nil || *meta.PaymentType != 3 {
		t.Errorf("当前实现 download.pay_type 优先: %v（上游应为入参 9）", meta.PaymentType)
	}
	if meta.FailureCode == nil || *meta.FailureCode != 4 {
		t.Errorf("当前实现 download.fail_process 优先: %v（上游应为入参 8）", meta.FailureCode)
	}
}

// 无 download 时回退到入参（两版一致）。
func TestConvertPaymentFallbackWithoutDownload(t *testing.T) {
	meta, err := Facts{}.Convert("H", "t", nil, nil, nil, nil, u32Ptr(9), u32Ptr(8), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if meta.PaymentType == nil || *meta.PaymentType != 9 {
		t.Errorf("payment_type=%v", meta.PaymentType)
	}
	if meta.FailureCode == nil || *meta.FailureCode != 8 {
		t.Errorf("failure_code=%v", meta.FailureCode)
	}
}

// 上游相关资源条目的 payment/failure 只取 download（不回退入参）。
// 当前 Go 实现回退到入参，同为已报差异。
func TestConvertRelatedResourcePaymentDocumentsDeviation(t *testing.T) {
	related := []RelatedResource{{Hash: "OTHER", Level: u32Ptr(4)}}
	meta, err := Facts{}.Convert("H", "t", nil, nil, related, nil, u32Ptr(9), u32Ptr(8), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Resources) != 1 {
		t.Fatalf("resources=%+v", meta.Resources)
	}
	if meta.Resources[0].PaymentType == nil || *meta.Resources[0].PaymentType != 9 {
		t.Errorf("当前实现回退入参 payment: %v（上游应为 nil）", meta.Resources[0].PaymentType)
	}
}

// 上游 language 是 Option<String>，wire 给空串时保留 Some("")；
// 当前实现把空串归一成 nil。已报差异，钉住现状。
func TestConvertEmptyLanguageDocumentsDeviation(t *testing.T) {
	meta, err := Facts{Language: strPtr("")}.Convert("H", "t", nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Language != nil {
		t.Errorf("当前实现空串→nil，得到 %v", meta.Language)
	}
}

func TestConvertTransParamEmptyAndBad(t *testing.T) {
	// nil / 空对象 → (nil, 空 resources, nil)，不连坐整行。
	for _, raw := range []any{nil, map[string]any{}} {
		rights, resources, suffix := ConvertTransParam(raw)
		if rights != nil {
			t.Errorf("raw=%v: rights=%+v", raw, rights)
		}
		if resources == nil || len(resources) != 0 {
			t.Errorf("raw=%v: resources=%+v", raw, resources)
		}
		if suffix != nil {
			t.Errorf("raw=%v: suffix=%v", raw, suffix)
		}
	}
}

// 上游对非对象 trans_param 走 decode_value(...).ok() → None，rights 为 nil；
// 当前 Go 实现 jsonutil.FromValue 宽容失败 → 零值 WireTrans → rights 非 nil
// （字段全 nil）。已报差异，钉住现状避免无意改动。
func TestConvertTransParamNonObjectDocumentsDeviation(t *testing.T) {
	for _, raw := range []any{"str", 42, []any{1}, true} {
		rights, resources, suffix := ConvertTransParam(raw)
		if rights == nil {
			t.Errorf("raw=%v: 当前实现应返回非 nil 零值 rights", raw)
			continue
		}
		if rights.QualityMap != nil || rights.CoverURL != nil || rights.VoiceAd != nil {
			t.Errorf("raw=%v: 零值 rights 不应有字段: %+v", raw, rights)
		}
		if len(resources) != 0 || suffix != nil {
			t.Errorf("raw=%v: resources=%+v suffix=%v", raw, resources, suffix)
		}
	}
}

func TestConvertTransParamFields(t *testing.T) {
	raw := map[string]any{
		"ogg_128_hash":      "o128",
		"ogg_128_filesize":  100,
		"ogg_320_hash":      "o320",
		"ogg_320_filesize":  200,
		"union_cover":       "https://u/{size}.jpg",
		"is_original":       1,
		"audio_privilege":   8,
		"free_for_ad":       2,
		"free_limited":      3,
		"cpy_grade":         4,
		"cpy_level":         5,
		"cpy_attr0":         6,
		"cpy_map":           "scope",
		"display":           7,
		"display_rate":      8,
		"pay_block_tpl":     9,
		"appid_block":       "apps",
		"musicpack_advance": 10,
		"hash_multitrack":   "mt",
		"songname_suffix":   "suffix",
		"language":          "国语",
		"hash_offset":       map[string]any{"start_ms": 100, "end_ms": 200},
		"voice_ad":          map[string]any{"start_ms": 1, "filesize": 2, "hash": "ad"},
		"qualitymap":        map[string]any{"attr0": 1, "attr1": 2, "bits": "x"},
		"ipmap":             map[string]any{"attr0": 3, "bits": "y"},
		"classmap":          map[string]any{"a": 1},
	}
	rights, resources, suffix := ConvertTransParam(raw)
	if rights == nil {
		t.Fatal("rights 为 nil")
	}
	if len(resources) != 2 {
		t.Fatalf("resources=%+v", resources)
	}
	if resources[0].Quality != "ogg_128" || resources[0].Hash == nil || *resources[0].Hash != "o128" {
		t.Errorf("ogg_128=%+v", resources[0])
	}
	if resources[1].Quality != "ogg_320" || resources[1].SizeBytes == nil || *resources[1].SizeBytes != 200 {
		t.Errorf("ogg_320=%+v", resources[1])
	}
	if rights.CoverURL == nil || *rights.CoverURL != "https://u/240.jpg" {
		t.Errorf("cover_url=%v", rights.CoverURL)
	}
	if rights.Preview == nil || rights.Preview.StartMS == nil || *rights.Preview.StartMS != 100 {
		t.Errorf("preview=%+v", rights.Preview)
	}
	if rights.VoiceAd == nil || rights.VoiceAd.Hash == nil || *rights.VoiceAd.Hash != "ad" {
		t.Errorf("voice_ad=%+v", rights.VoiceAd)
	}
	if rights.QualityMap == nil || rights.QualityMap.Attr0 == nil || *rights.QualityMap.Attr0 != 1 {
		t.Errorf("qualitymap=%+v", rights.QualityMap)
	}
	if rights.IPMap == nil || rights.IPMap.Attr0 == nil || *rights.IPMap.Attr0 != 3 {
		t.Errorf("ipmap=%+v", rights.IPMap)
	}
	if rights.Classification == nil || len(*rights.Classification) != 1 {
		t.Errorf("classmap=%+v", rights.Classification)
	}
	if rights.OriginalityCode == nil || *rights.OriginalityCode != 1 {
		t.Errorf("is_original=%v", rights.OriginalityCode)
	}
	if rights.AudioPrivilege == nil || *rights.AudioPrivilege != 8 {
		t.Errorf("audio_privilege=%v", rights.AudioPrivilege)
	}
	if rights.FreeForAd == nil || *rights.FreeForAd != 2 || rights.FreeLimited == nil || *rights.FreeLimited != 3 {
		t.Errorf("free=%v/%v", rights.FreeForAd, rights.FreeLimited)
	}
	if rights.MultitrackHash == nil || *rights.MultitrackHash != "mt" {
		t.Errorf("multitrack=%v", rights.MultitrackHash)
	}
	if rights.BlockedApplications == nil || *rights.BlockedApplications != "apps" {
		t.Errorf("appid_block=%v", rights.BlockedApplications)
	}
	if rights.PaymentTemplate == nil || *rights.PaymentTemplate != 9 {
		t.Errorf("pay_block_tpl=%v", rights.PaymentTemplate)
	}
	if rights.AdvanceCode == nil || *rights.AdvanceCode != 10 {
		t.Errorf("musicpack_advance=%v", rights.AdvanceCode)
	}
	if suffix == nil || *suffix != "suffix" {
		t.Errorf("suffix=%v", suffix)
	}
	// songname_suffix 也进入 metadata.title_suffix。
	meta, err := Facts{TransParam: raw}.Convert("H", "t", nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if meta.TitleSuffix == nil || *meta.TitleSuffix != "suffix" {
		t.Errorf("title_suffix=%v", meta.TitleSuffix)
	}
	if meta.Rights == nil {
		t.Fatal("metadata.rights 为 nil")
	}
}

func TestConvertTransParamOnlyOneOgg(t *testing.T) {
	// 只有 size 没有 hash 也算一条（上游 hash.is_none() && size.is_none() 才跳过）。
	rights, resources, _ := ConvertTransParam(map[string]any{"ogg_320_filesize": 5})
	if rights == nil {
		t.Fatal("rights 为 nil")
	}
	if len(resources) != 1 || resources[0].Quality != "ogg_320" || resources[0].Hash != nil {
		t.Fatalf("resources=%+v", resources)
	}
}

func TestConvertTransParamPreviewEmpty(t *testing.T) {
	// 全字段 None 的 hash_offset 被丢弃（IsEmpty）。
	rights, _, _ := ConvertTransParam(map[string]any{"hash_offset": map[string]any{}})
	if rights == nil {
		t.Fatal("rights 为 nil")
	}
	if rights.Preview != nil {
		t.Fatalf("空预览应丢弃: %+v", rights.Preview)
	}
}

func TestConvertFilenameArtistInMetadata(t *testing.T) {
	// 无歌手名时 metadata.filename_artist_name 从文件名前缀推断。
	meta, err := Facts{}.Convert("H", "周杰伦 - 晴天.mp3", nil, []Singer{{Name: ""}}, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if meta.FilenameArtistName == nil || *meta.FilenameArtistName != "周杰伦" {
		t.Fatalf("filename_artist_name=%v", meta.FilenameArtistName)
	}
	// 原始文件名完整保留。
	if meta.SourceFileName != "周杰伦 - 晴天.mp3" {
		t.Fatalf("source_file_name=%q", meta.SourceFileName)
	}
}

func TestConvertRelatedNilSlicesNormalized(t *testing.T) {
	// 传 nil slice 时 metadata 里是空 slice（可序列化为 []）。
	meta, err := Facts{}.Convert("H", "t", nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(meta.SourceFileName, "t") {
		t.Fatal("source_file_name 异常")
	}
	if meta.RelatedResources == nil || meta.Downloads == nil {
		t.Fatalf("nil slice 未归一: related=%v downloads=%v", meta.RelatedResources, meta.Downloads)
	}
}

func boolPtr(v bool) *bool { return &v }

func equalBool(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func equalU64(a, b *uint64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
