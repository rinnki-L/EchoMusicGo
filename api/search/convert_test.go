package search

import (
	"encoding/json"
	"strings"
	"testing"

	"probe/apierr"
	"probe/domain"
)

// 真实响应片段（按上游 wire 键名构造：MixSongID/FileHash/SongName/Singers…）。
// 上游测试 fixture 不入库，这里只保留 convert 需要的字段。
func songPage(lists string) []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"page":1,"pagesize":30,"total":2,"lists":` + lists + `}}`)
}

const songRow = `{
	"Audioid": 123456,
	"MixSongID": "32100650",
	"FileHash": "0A1B2C3D4E5F60718293A4B5C6D7E8F9",
	"SongName": "晴天",
	"Singers": [{"id": 3520, "name": "周杰伦"}, {"id": 0, "name": "合唱"}],
	"AlbumID": "1234",
	"AlbumName": "叶惠美",
	"Duration": 269,
	"Image": "https://imge.kugou.com/stdmusic/{size}/cover.jpg",
	"Privilege": 8,
	"PayType": 3,
	"IsOriginal": 1,
	"OldCpy": 0,
	"FailProcess": 2,
	"HQFileHash": "AAAA1111BBBB2222CCCC3333DDDD4444",
	"HQFileSize": 1000,
	"HQBitrate": 320,
	"HQDuration": 269,
	"HQExtName": "mp3",
	"HQPrivilege": 10,
	"SQFileHash": "EEEE5555FFFF6666AAAA7777BBBB8888",
	"SQFileSize": 3000,
	"SQBitrate": 999,
	"SQDuration": 269,
	"SQExtName": "flac",
	"ResFileHash": "",
	"ResFileSize": null,
	"trans_param": {
		"ogg_128_hash": "11112222333344445555666677778888",
		"ogg_128_filesize": 900,
		"ogg_320_hash": null,
		"ogg_320_filesize": null,
		"union_cover": "https://imge.kugou.com/union/{size}/x.jpg",
		"is_original": 1,
		"audio_privilege": 8,
		"cpy_grade": 2,
		"language": "国语",
		"hash_offset": {"start_byte": null},
		"voice_ad": {"start_ms": 5, "filesize": 6, "hash": "adhash"}
	}
}`

func TestConvertSongPage(t *testing.T) {
	results, err := Convert(KindSong, songPage("["+songRow+"]"))
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsSongs {
		t.Fatalf("kind=%q", results.Kind)
	}
	page, ok := results.Value.(*domain.Page[domain.SearchSong])
	if !ok {
		t.Fatalf("value 类型=%T", results.Value)
	}
	if page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 30 {
		t.Fatalf("分页字段=%+v", page)
	}
	if page.Total == nil || *page.Total != 2 {
		t.Fatalf("total=%v", page.Total)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items=%d", len(page.Items))
	}
	s := page.Items[0]
	if s.ID != "32100650" || s.Hash != "0A1B2C3D4E5F60718293A4B5C6D7E8F9" || s.Title != "晴天" {
		t.Fatalf("标识字段=%+v", s.SongSummary)
	}
	if s.AudioID == nil || *s.AudioID != 123456 {
		t.Fatalf("audio_id=%v", s.AudioID)
	}
	if len(s.Artists) != 2 || s.Artists[0].ID == nil || *s.Artists[0].ID != 3520 {
		t.Fatalf("artists=%+v", s.Artists)
	}
	if s.AlbumID != "1234" || s.AlbumTitle == nil || *s.AlbumTitle != "叶惠美" {
		t.Fatalf("album=%v/%v", s.AlbumID, s.AlbumTitle)
	}
	if s.DurationMS == nil || *s.DurationMS != 269000 {
		t.Fatalf("duration_ms=%v（秒→毫秒）", s.DurationMS)
	}
	if s.CoverURL != "https://imge.kugou.com/stdmusic/240/cover.jpg" {
		t.Fatalf("cover_url=%q（{size}→240）", s.CoverURL)
	}
	// AlbumPrivilege 缺失 → 回退行级 Privilege（search.rs:320-322）。
	if s.Privilege == nil || *s.Privilege != 8 {
		t.Fatalf("privilege=%v", s.Privilege)
	}
	// IsOriginal=1 → true；原始码保留。
	if s.Original == nil || !*s.Original {
		t.Fatalf("original=%v", s.Original)
	}
	if s.OriginalCode == nil || *s.OriginalCode != 1 {
		t.Fatalf("original_code=%v", s.OriginalCode)
	}
	if s.Metadata.PaymentType == nil || *s.Metadata.PaymentType != 3 {
		t.Fatalf("payment_type=%v", s.Metadata.PaymentType)
	}
	if s.Metadata.FailureCode == nil || *s.Metadata.FailureCode != 2 {
		t.Fatalf("failure_code=%v", s.Metadata.FailureCode)
	}
	// 音质资源：320 / flac / ogg_128（Res 全空被跳过）。
	qualities := map[string]domain.AudioResource{}
	for _, r := range s.Metadata.Resources {
		qualities[r.Quality] = r
	}
	hq, ok := qualities["320"]
	if !ok {
		t.Fatalf("缺 320 资源: %+v", s.Metadata.Resources)
	}
	if hq.BitRateBPS == nil || *hq.BitRateBPS != 320000 {
		t.Fatalf("320 bit_rate_bps=%v（kbps→bps）", hq.BitRateBPS)
	}
	if hq.DurationMS == nil || *hq.DurationMS != 269000 {
		t.Fatalf("320 duration_ms=%v", hq.DurationMS)
	}
	if hq.Extension == nil || *hq.Extension != "mp3" {
		t.Fatalf("320 extension=%v", hq.Extension)
	}
	if _, ok := qualities["flac"]; !ok {
		t.Fatal("缺 flac 资源")
	}
	ogg, ok := qualities["ogg_128"]
	if !ok {
		t.Fatal("缺 ogg_128 资源（trans_param）")
	}
	if ogg.Extension == nil || *ogg.Extension != "ogg" {
		t.Fatalf("ogg extension=%v", ogg.Extension)
	}
	if _, ok := qualities["high"]; ok {
		t.Fatal("Res 全空的 high 资源不应出现")
	}
	// 权益：hash_offset 全零 → 预览为空被丢弃；union_cover 走 {size} 替换。
	if s.Metadata.Rights == nil {
		t.Fatal("缺 rights")
	}
	if s.Metadata.Rights.Preview != nil {
		t.Fatalf("空预览应被丢弃: %+v", s.Metadata.Rights.Preview)
	}
	if s.Metadata.Rights.CoverURL == nil || *s.Metadata.Rights.CoverURL != "https://imge.kugou.com/union/240/x.jpg" {
		t.Fatalf("rights.cover_url=%v", s.Metadata.Rights.CoverURL)
	}
	if s.Metadata.Rights.VoiceAd == nil || s.Metadata.Rights.VoiceAd.Hash == nil || *s.Metadata.Rights.VoiceAd.Hash != "adhash" {
		t.Fatalf("voice_ad=%+v", s.Metadata.Rights.VoiceAd)
	}
}

func TestConvertEmptyResults(t *testing.T) {
	// lists 缺失 / null / {} / [] 都得到空 items（上游 list 宽容）。
	for _, data := range []string{
		`{"page":1,"pagesize":30,"total":0,"lists":[]}`,
		`{"page":1,"pagesize":30,"total":0,"lists":null}`,
		`{"page":1,"pagesize":30,"total":0,"lists":{}}`,
		`{"page":1,"pagesize":30,"total":0}`,
		`{}`,
	} {
		results, err := Convert(KindSong, []byte(`{"status":1,"error_code":0,"data":`+data+`}`))
		if err != nil {
			t.Fatalf("data=%s: %v", data, err)
		}
		page := results.Value.(*domain.Page[domain.SearchSong])
		if page.Items == nil {
			t.Fatalf("data=%s: items 应为空 slice 而非 nil", data)
		}
		if len(page.Items) != 0 {
			t.Fatalf("data=%s: items=%d", data, len(page.Items))
		}
	}
}

// 差异：上游 Envelope 的 data 是 `#[serde(default)] Value`（缺失 → Null），
// 随后 `from_value::<WirePage<T>>(Null)` 失败 → decode；当前 decodePage 对
// nil data 跳过解码，直接返回空页成功。钉住现状，差异已写入任务报告。
func TestConvertNullOrMissingDataDocumentsDeviation(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":null}`,
	} {
		for _, kind := range []SearchKind{KindSong, KindAlbum, KindAuthor, KindSpecial, KindLyric, KindMv} {
			results, err := Convert(kind, []byte(raw))
			if err != nil {
				t.Fatalf("kind=%v raw=%s: %v", kind, raw, err)
			}
			if results.Kind == "" {
				t.Fatalf("kind=%v raw=%s: 结果 kind 为空", kind, raw)
			}
			if results.Value == nil {
				t.Fatalf("kind=%v raw=%s: 结果 Value 为 nil", kind, raw)
			}
			if items := itemCount(t, results); items != 0 {
				t.Fatalf("kind=%v raw=%s: items=%d，应得到空页", kind, raw, items)
			}
		}
	}
}

// itemCount 按 kind 取出空页的 items 长度，避免在表驱动里写六份断言。
func itemCount(t *testing.T, results *SearchResults) int {
	t.Helper()
	switch page := results.Value.(type) {
	case *domain.Page[domain.SearchSong]:
		if page.Items == nil {
			t.Fatal("items 应为空 slice 而非 nil")
		}
		return len(page.Items)
	case *domain.Page[domain.AlbumSummary]:
		if page.Items == nil {
			t.Fatal("items 应为空 slice 而非 nil")
		}
		return len(page.Items)
	case *domain.Page[domain.ArtistSummary]:
		if page.Items == nil {
			t.Fatal("items 应为空 slice 而非 nil")
		}
		return len(page.Items)
	case *domain.Page[domain.PlaylistSummary]:
		if page.Items == nil {
			t.Fatal("items 应为空 slice 而非 nil")
		}
		return len(page.Items)
	case *domain.Page[domain.LyricHit]:
		if page.Items == nil {
			t.Fatal("items 应为空 slice 而非 nil")
		}
		return len(page.Items)
	case *domain.Page[domain.MvSummary]:
		if page.Items == nil {
			t.Fatal("items 应为空 slice 而非 nil")
		}
		return len(page.Items)
	default:
		t.Fatalf("未知 page 类型 %T", results.Value)
		return 0
	}
}

func TestConvertStatusErrors(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantKind string
		wantCode *int64
	}{
		{"业务错误码 152", `{"status":0,"error_code":152,"data":null}`, apierr.KindBusiness, i64(152)},
		{"status=1 但码非 0", `{"status":1,"error_code":20018,"data":{}}`, apierr.KindBusiness, i64(20018)},
		{"status=0 码 0", `{"status":0,"error_code":0,"data":{}}`, apierr.KindBusiness, i64(0)},
		{"status 缺失", `{"error_code":0,"data":{}}`, apierr.KindBusiness, i64(0)},
	}
	for _, c := range cases {
		for _, kind := range []SearchKind{KindSong, KindAlbum, KindAuthor, KindSpecial, KindLyric, KindMv} {
			_, err := Convert(kind, []byte(c.raw))
			if err == nil {
				t.Fatalf("%s kind=%v: 期望失败", c.name, kind)
			}
			apiErr, ok := err.(*apierr.ApiError)
			if !ok {
				t.Fatalf("%s: 错误类型=%T", c.name, err)
			}
			if apiErr.Kind != c.wantKind {
				t.Errorf("%s kind=%v: kind=%q want %q", c.name, kind, apiErr.Kind, c.wantKind)
			}
			if apiErr.Code == nil || *apiErr.Code != *c.wantCode {
				t.Errorf("%s kind=%v: code=%v want %d", c.name, kind, apiErr.Code, *c.wantCode)
			}
		}
	}
}

// 上游 Envelope 的 status/error_code 走 `response::scalar` 且无 default，
// 缺键即 decode 失败；当前 Go 版 wireEnvelope 是普通结构体，缺键保持零值：
// `{"status":1}`（缺 error_code）会被当成成功，`{"error_code":0}`（缺 status）
// 得到 business(0)。已写入任务报告，钉住现状避免无意改动。
func TestConvertMissingEnvelopeKeysDocumentsDeviation(t *testing.T) {
	if _, err := Convert(KindSong, []byte(`{"status":1}`)); err != nil {
		t.Fatalf("当前实现缺 error_code 仍成功，得到 %v（上游应为 decode）", err)
	}
	_, err := Convert(KindSong, []byte(`{"error_code":0,"data":{}}`))
	if err == nil {
		t.Fatal("当前实现缺 status → business(0)，不应成功")
	}
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindBusiness ||
		apiErr.Code == nil || *apiErr.Code != 0 {
		t.Fatalf("err=%v（上游应为 decode）", err)
	}
}

func TestConvertMalformedJSON(t *testing.T) {
	for _, raw := range []string{``, `not json`, `{"status":"x","error_code":0}`, `{"status":1,"error_code":0} trailing`, `[]`} {
		_, err := Convert(KindSong, []byte(raw))
		if err == nil {
			t.Fatalf("raw=%q 期望 decode 失败", raw)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindDecode {
			t.Fatalf("raw=%q err=%v，期望 decode", raw, err)
		}
	}
}

func TestConvertNumericAndStringScalars(t *testing.T) {
	// 上游 numeric/text 宽容：数字字段可用字符串，文本字段可用数字。
	row := `{
		"MixSongID": 32144422,
		"FileHash": 12345,
		"SongName": 67890,
		"Singers": [{"id": "3520", "name": 123}],
		"AlbumID": 42,
		"AlbumName": 43,
		"Duration": "269",
		"Privilege": "8",
		"IsOriginal": "1",
		"Audioid": "99"
	}`
	results, err := Convert(KindSong, songPage("["+row+"]"))
	if err != nil {
		t.Fatal(err)
	}
	s := results.Value.(*domain.Page[domain.SearchSong]).Items[0]
	if s.ID != "32144422" || s.Hash != "12345" || s.Title != "67890" {
		t.Fatalf("text 语义=%+v", s.SongSummary)
	}
	if s.AlbumID != "42" || s.AlbumTitle == nil || *s.AlbumTitle != "43" {
		t.Fatalf("album=%v/%v", s.AlbumID, s.AlbumTitle)
	}
	if s.DurationMS == nil || *s.DurationMS != 269000 {
		t.Fatalf("字符串 Duration 未解码: %v", s.DurationMS)
	}
	if s.Privilege == nil || *s.Privilege != 8 {
		t.Fatalf("字符串 Privilege 未解码: %v", s.Privilege)
	}
	if s.AudioID == nil || *s.AudioID != 99 {
		t.Fatalf("字符串 Audioid 未解码: %v", s.AudioID)
	}
	if s.Original == nil || !*s.Original {
		t.Fatalf("字符串 IsOriginal 未解码: %v", s.Original)
	}
	if len(s.Artists) != 1 || s.Artists[0].ID == nil || *s.Artists[0].ID != 3520 || s.Artists[0].Name != "123" {
		t.Fatalf("artists=%+v", s.Artists)
	}
}

func TestConvertMissingFieldsKeepOtherRows(t *testing.T) {
	// 对齐 contracts.rs:1257-1280：缺 MixSongID 只让该字段为空，行数与其它字段保留。
	row := `{"SongName":"稻香","FileHash":"F","Singers":null,"AlbumName":null}`
	results, err := Convert(KindSong, songPage("["+row+"]"))
	if err != nil {
		t.Fatal(err)
	}
	s := results.Value.(*domain.Page[domain.SearchSong]).Items[0]
	if s.ID != "" {
		t.Fatalf("缺 MixSongID 应为空串，得到 %q", s.ID)
	}
	if s.Title != "稻香" || s.Hash != "F" {
		t.Fatalf("其它字段被连坐: %+v", s.SongSummary)
	}
	if s.Artists == nil || len(s.Artists) != 0 {
		t.Fatalf("null Singers 应为空 slice: %+v", s.Artists)
	}
	if s.AlbumTitle == nil || *s.AlbumTitle != "" {
		t.Fatalf("AlbumName 缺失仍应给出 Some(\"\")（search.rs:552）: %v", s.AlbumTitle)
	}
	if s.DurationMS != nil || s.Privilege != nil || s.AudioID != nil {
		t.Fatalf("缺失的可选字段应为 nil: %+v", s.SongSummary)
	}
	if s.Metadata.Resources == nil {
		t.Fatal("resources 应为空 slice 而非 nil")
	}
}

func TestConvertAlbumRows(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"page":1,"pagesize":20,"total":1,"lists":[
		{"albumid":5,"albumname":"叶惠美","singers":[{"id":3520,"name":"周杰伦"}],
		 "img":"https://x/{size}.jpg","songcount":11,"publish_time":"2003-07-31"}]}}`
	results, err := Convert(KindAlbum, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsAlbums {
		t.Fatalf("kind=%q", results.Kind)
	}
	a := results.Value.(*domain.Page[domain.AlbumSummary]).Items[0]
	if a.ID == nil || *a.ID != 5 || a.Title != "叶惠美" {
		t.Fatalf("album=%+v", a)
	}
	if a.CoverURL != "https://x/240.jpg" {
		t.Fatalf("cover=%q", a.CoverURL)
	}
	if a.SongCount == nil || *a.SongCount != 11 || a.PublishedAt != "2003-07-31" {
		t.Fatalf("album=%+v", a)
	}
}

func TestConvertAuthorRows(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"lists":[
		{"AuthorId":3520,"AuthorName":"周杰伦","Avatar":"https://a/{size}.jpg",
		 "AlbumCount":40,"AudioCount":600,"FansNum":9000}]}}`
	results, err := Convert(KindAuthor, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsArtists {
		t.Fatalf("kind=%q", results.Kind)
	}
	a := results.Value.(*domain.Page[domain.ArtistSummary]).Items[0]
	if a.ID == nil || *a.ID != 3520 || a.Name != "周杰伦" {
		t.Fatalf("artist=%+v", a)
	}
	// Author.avatar 走 text 语义，不做 {size} 替换（与 Album.img 不同）。
	if a.AvatarURL != "https://a/{size}.jpg" {
		t.Fatalf("avatar=%q", a.AvatarURL)
	}
	if a.AlbumCount == nil || *a.AlbumCount != 40 || a.SongCount == nil || *a.SongCount != 600 {
		t.Fatalf("artist=%+v", a)
	}
	if a.Fans == nil || *a.Fans != 9000 {
		t.Fatalf("fans=%v", a.Fans)
	}
}

func TestConvertSpecialRows(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"lists":[
		{"specialid":9,"specialname":"热歌","gid":"g-1","suid":"u-1","nickname":"小编",
		 "img":"https://s/x.jpg","song_count":50,"play_count":"123456"},
		{"specialid":10,"specialname":"坏计数","play_count":"abc"},
		{"specialname":"缺字段"}
	]}}`
	results, err := Convert(KindSpecial, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsPlaylists {
		t.Fatalf("kind=%q", results.Kind)
	}
	items := results.Value.(*domain.Page[domain.PlaylistSummary]).Items
	if len(items) != 3 {
		t.Fatalf("items=%d", len(items))
	}
	if items[0].ID == nil || *items[0].ID != 9 || items[0].GlobalID != "g-1" || items[0].CreatorID != "u-1" {
		t.Fatalf("playlist=%+v", items[0])
	}
	if items[0].PlayCount == nil || *items[0].PlayCount != 123456 {
		t.Fatalf("play_count=%v", items[0].PlayCount)
	}
	if items[1].PlayCount != nil {
		t.Fatalf("非数字 play_count 应为 nil: %v", items[1].PlayCount)
	}
	if items[2].ID != nil || items[2].SongCount != nil || items[2].PlayCount != nil {
		t.Fatalf("缺字段应保持零值: %+v", items[2])
	}
}

func TestConvertLyricRows(t *testing.T) {
	// Lyric 的 MixSongID 可能是数字（search.rs:481-516 注释）。
	raw := `{"status":1,"error_code":0,"data":{"lists":[
		{"MixSongID":32144422,"FileHash":"H","SongName":"晴天","Singers":[{"id":1,"name":"A"}],
		 "AlbumID":"9","TimeLength":269,"Image":"https://i/{size}.jpg","Privilege":8,
		 "LyricID":77,"Lyric":"故事的小黄花","AlbumPrivilege":12,"IsOriginal":0}
	]}}`
	results, err := Convert(KindLyric, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsLyrics {
		t.Fatalf("kind=%q", results.Kind)
	}
	hit := results.Value.(*domain.Page[domain.LyricHit]).Items[0]
	if hit.Song.ID != "32144422" {
		t.Fatalf("数字 MixSongID 应转文本: %q", hit.Song.ID)
	}
	if hit.Song.DurationMS == nil || *hit.Song.DurationMS != 269000 {
		t.Fatalf("duration=%v（TimeLength）", hit.Song.DurationMS)
	}
	if hit.Song.AlbumTitle != nil {
		t.Fatalf("lyric 结果 album_title 恒为 nil: %v", hit.Song.AlbumTitle)
	}
	// AlbumPrivilege 优先于行级 Privilege。
	if hit.Song.Privilege == nil || *hit.Song.Privilege != 12 {
		t.Fatalf("privilege=%v", hit.Song.Privilege)
	}
	if hit.LyricID == nil || *hit.LyricID != 77 || hit.Excerpt != "故事的小黄花" {
		t.Fatalf("lyric=%+v", hit)
	}
	if hit.Metadata.OriginalityCode == nil || *hit.Metadata.OriginalityCode != 0 {
		t.Fatalf("originality=%v", hit.Metadata.OriginalityCode)
	}
}

func TestConvertMvRows(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"lists":[
		{"MvID":88,"MvHash":"MVHASH","MvName":"晴天 MV","Singers":[{"id":1,"name":"A"}],
		 "Duration":269,"Pic":"https://p/{size}.jpg"}
	]}}`
	results, err := Convert(KindMv, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsMvs {
		t.Fatalf("kind=%q", results.Kind)
	}
	m := results.Value.(*domain.Page[domain.MvSummary]).Items[0]
	if m.ID == nil || *m.ID != 88 || m.Hash != "MVHASH" || m.Title != "晴天 MV" {
		t.Fatalf("mv=%+v", m)
	}
	if m.DurationMS == nil || *m.DurationMS != 269000 {
		t.Fatalf("duration=%v", m.DurationMS)
	}
	if m.ThumbnailFile != "https://p/{size}.jpg" {
		t.Fatalf("thumbnail=%q（Pic 走 text，不替换）", m.ThumbnailFile)
	}
}

func TestConvertRejectsUnknownKind(t *testing.T) {
	_, err := Convert(SearchKind(99), []byte(`{"status":1,"error_code":0,"data":{}}`))
	if err == nil {
		t.Fatal("未知 kind 应失败")
	}
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("err=%v，期望 input", err)
	}
}

func TestConvertOverflowingScalars(t *testing.T) {
	// Duration 超出 uint64*1000 → duration_ms 为 nil，而不是静默错值。
	row := `{"SongName":"x","Duration":18446744073709552}`
	results, err := Convert(KindSong, songPage("["+row+"]"))
	if err != nil {
		t.Fatal(err)
	}
	s := results.Value.(*domain.Page[domain.SearchSong]).Items[0]
	if s.DurationMS != nil {
		t.Fatalf("溢出应得到 nil，得到 %d", *s.DurationMS)
	}
	// 纯数字 token 超出 uint64 范围：Optional 宽容 → nil，不连坐整行。
	row = `{"SongName":"y","Duration":184467440737095516160}`
	results, err = Convert(KindSong, songPage("["+row+"]"))
	if err != nil {
		t.Fatal(err)
	}
	s = results.Value.(*domain.Page[domain.SearchSong]).Items[0]
	if s.DurationMS != nil || s.Title != "y" {
		t.Fatalf("溢出 token 应宽容为 nil: %+v", s.SongSummary)
	}
}

func TestConvertRowsWithBadShapes(t *testing.T) {
	// 列表元素不是对象 → decode 错误（上游 from_value 对 Vec 元素严格）。
	for _, lists := range []string{`[1]`, `["x"]`, `[[1]]`} {
		_, err := Convert(KindSong, songPage(lists))
		if err == nil {
			t.Fatalf("lists=%s 期望 decode 失败", lists)
		}
	}
}

// 上游 response::list 对元素走 from_value::<Song>，null 元素会失败；
// 当前 Go 实现把 null 元素解成零值行（不报错）。这里记录现状，差异已写入
// 任务报告，未改生产代码。
func TestConvertNullRowIsLenientUnlikeUpstream(t *testing.T) {
	results, err := Convert(KindSong, songPage(`[null]`))
	if err != nil {
		// 若未来按上游收紧，这里失败即提示更新测试与报告。
		t.Fatalf("当前实现对 null 行宽容，不应报错: %v", err)
	}
	items := results.Value.(*domain.Page[domain.SearchSong]).Items
	if len(items) != 1 || items[0].Title != "" {
		t.Fatalf("null 行应解成零值: %+v", items)
	}
}

func TestMarshalResultsShape(t *testing.T) {
	results, err := Convert(KindSong, songPage("["+songRow+"]"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := marshalResults(results)
	if err != nil {
		t.Fatal(err)
	}
	var obj struct {
		Kind string          `json:"kind"`
		Page json.RawMessage `json:"page"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	if obj.Kind != "songs" {
		t.Fatalf("kind=%q", obj.Kind)
	}
	var page map[string]any
	if err := json.Unmarshal(obj.Page, &page); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"page", "page_size", "total", "items"} {
		if _, ok := page[key]; !ok {
			t.Errorf("page 缺键 %s: %s", key, obj.Page)
		}
	}
	if !strings.Contains(string(obj.Page), `"title":"晴天"`) {
		t.Fatalf("page 未平铺 SongSummary 字段: %s", obj.Page)
	}
}

func TestMarshalResultsEncodingFailure(t *testing.T) {
	// 不可编码的值（chan）→ internal 错误，而不是 panic 或部分输出。
	_, err := marshalResults(&domain.SearchResults{Kind: "songs", Value: make(chan int)})
	if err == nil {
		t.Fatal("不可编码的值应失败")
	}
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInternal {
		t.Fatalf("err=%v，期望 internal", err)
	}
}

func i64(v int64) *int64 { return &v }
