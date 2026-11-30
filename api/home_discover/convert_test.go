package home_discover

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConvertMapsOnlySongItems(t *testing.T) {
	raw := `{"status":1,"errcode":0,"data":{"items":[
      {"item_type":"song","item_id":"i1","alg_path":"a1",
       "extra":{"start_time":"12"},
       "song_info":{
         "mixsongid":"","album_audio_id":123,"audio_id":7,"ori_album_id":9,
         "album_name":"专辑","album_cover":"https://img/{size}/c.jpg","songname":"歌",
         "author_name":"歌手","privilege":8,"pay_type":2,"fail_process":3,"has_obbligato":1,
         "hash_128":"","hash_320":"H320","hash_flac":"HFLAC",
         "filesize_128":10,"timelength_128":null,"timelength_320":100,
         "trans_param":{"language":"国语","cpy_attr0":"18446744073709551615","union_cover":"https://img/{size}/r.jpg","cid":99},
         "provider_key":{"x":1}
       }},
      {"item_type":"album","item_id":"i2"},
      {"item_type":"song","item_id":"i3"}
    ]}}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("items=%d，期望 1", len(got.Items))
	}
	if len(got.UnmappedItems) != 2 {
		t.Fatalf("unmapped=%d，期望 2", len(got.UnmappedItems))
	}
	item := got.Items[0]
	if item.ItemID != "i1" || item.AlgPath != "a1" || item.StartTime == nil || *item.StartTime != "12" {
		t.Errorf("item=%+v", item)
	}
	song := item.Song
	if song.ID != "123" || song.Hash != "H320" || song.Title != "歌" ||
		song.AlbumID != "9" || song.AlbumTitle == nil || *song.AlbumTitle != "专辑" {
		t.Errorf("summary=%+v", song.SongSummary)
	}
	if song.DurationMS == nil || *song.DurationMS != 100 {
		t.Errorf("duration 应回退 timelength_320: %v", song.DurationMS)
	}
	if song.CoverURL != "https://img/240/c.jpg" || song.Privilege == nil || *song.Privilege != 8 {
		t.Errorf("cover/privilege=%+v", song.SongSummary)
	}
	if len(song.Artists) != 1 || song.Artists[0].Name != "歌手" || song.Artists[0].ID != nil {
		t.Errorf("artists=%+v", song.Artists)
	}
	m := song.Metadata
	if m.AudioID == nil || *m.AudioID != 7 || m.Language == nil || *m.Language != "国语" ||
		m.HasAccompaniment == nil || !*m.HasAccompaniment ||
		m.PaymentType == nil || *m.PaymentType != 2 ||
		m.FailureCode == nil || *m.FailureCode != 3 {
		t.Errorf("metadata=%+v", m)
	}
	if m.Rights.CopyrightAttributes == nil || *m.Rights.CopyrightAttributes != 18446744073709551615 {
		t.Errorf("rights=%+v", m.Rights)
	}
	// trans_param 的 ogg 资源未给出，只有 3 档固定资源。
	if len(m.Resources) != 3 || m.Resources[0].Quality != "128" || m.Resources[2].Quality != "flac" {
		t.Fatalf("resources=%+v", m.Resources)
	}
	if m.Resources[0].Hash == nil || *m.Resources[0].Hash != "" {
		t.Errorf("128 hash 应保留空串: %+v", m.Resources[0])
	}
	// provider_extension 保留未映射键（cid / provider_key），不泄露已映射的 union_cover。
	if len(m.ProviderExtension) == 0 {
		t.Fatal("provider_extension 不应为空")
	}
	text := string(m.ProviderExtension)
	if !strings.Contains(text, "cid") || !strings.Contains(text, "provider_key") {
		t.Errorf("provider_extension 缺少未映射键: %s", text)
	}
	if strings.Contains(text, "union_cover") || strings.Contains(text, "album_audio_id") {
		t.Errorf("provider_extension 不应包含已映射键: %s", text)
	}
	var ext map[string]json.RawMessage
	if err := json.Unmarshal(m.ProviderExtension, &ext); err != nil {
		t.Errorf("provider_extension 非法 JSON: %v", err)
	}
}

func TestConvertEmptyAndErrors(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"errcode":0}`))
	if err != nil || len(got.Items) != 0 || got.UnmappedItems == nil {
		t.Fatalf("缺 data=%+v %v", got, err)
	}
	if _, err := Convert([]byte(`{"status":0,"errcode":400,"data":{"items":[]}}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`x`)); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
}

func TestConvertIgnoresEmptyStartTime(t *testing.T) {
	raw := `{"status":1,"errcode":0,"data":{"items":[{"item_type":"song","extra":{"start_time":""},"song_info":{}}]}}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got.Items[0].StartTime != nil {
		t.Errorf("空 start_time 应为 nil: %v", *got.Items[0].StartTime)
	}
}
