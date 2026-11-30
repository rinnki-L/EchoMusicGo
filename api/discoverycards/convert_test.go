package discoverycards

import (
	"encoding/json"
	"errors"
	"testing"

	"probe/apierr"
)

func TestConvertUnknownSongFieldsSurvive(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"song_list":[
		{"mixsongid":"41","ori_audio_name":"Title","suffix_audio_name":"Live",
		 "extra_fact":{"value":7},"audio_info":{"hash":"H","filesize_320":123}}]}}`)
	card, err := Convert(3001, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Songs) != 1 {
		t.Fatalf("songs=%d", len(card.Songs))
	}
	song := card.Songs[0]
	if song.Title != "Title (Live)" {
		t.Errorf("title=%q，期望标题回退 ori_audio_name + suffix", song.Title)
	}
	if song.Hash != "H" || song.ID != "41" {
		t.Errorf("song id/hash=%q/%q", song.ID, song.Hash)
	}
	var extension map[string]any
	if err := json.Unmarshal(song.Metadata.ProviderExtension, &extension); err != nil {
		t.Fatalf("provider_extension 不是对象: %v", err)
	}
	fact, ok := extension["extra_fact"].(map[string]any)
	if !ok || fact["value"] != float64(7) {
		t.Fatalf("未映射字段丢失: %v", extension)
	}
	if _, ok := extension["songname"]; ok {
		t.Fatalf("已消费字段不应留在 provider_extension: %v", extension)
	}
}

func TestConvertStyleGroupsAndDescription(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{
		"card_info":{"card_title":"风格"},
		"tag_list":[
			{"label_id":9,"label_name":"流行","label_desc":"d","label_color":"#fff",
			 "top_cover_pic":"http://c.example/{size}.jpg",
			 "song_list":[{"mixsongid":"1","songname":"A","audio_info":{"hash":"H1"}},
			              {"mixsongid":"2","songname":"B","audio_info":{"hash":"H2"}}]},
			{"label_id":10,"label_name":"摇滚","cover_pic":"http://c.example/p.png",
			 "song_list":[{"mixsongid":"3","songname":"C","audio_info":{"hash":"H3"}}]},
			{"label_id":11,"label_name":"电子","song_list":[]},
			{"label_id":12,"label_name":"说唱","song_list":[{"mixsongid":"4","songname":"D","audio_info":{"hash":"H4"}}]}
		],
		"song_count":4,
		"keep_me":"x"}}`)
	card, err := Convert(3103, raw)
	if err != nil {
		t.Fatal(err)
	}
	if card.Description != "流行 · 摇滚 · 电子" {
		t.Errorf("description=%q", card.Description)
	}
	if card.Title != "风格" {
		t.Errorf("title=%q", card.Title)
	}
	if len(card.Songs) != 4 {
		t.Fatalf("songs=%d", len(card.Songs))
	}
	if len(card.Groups) != 4 {
		t.Fatalf("groups=%d", len(card.Groups))
	}
	if card.Groups[0].StartIndex != 0 || card.Groups[0].SongCount != 2 ||
		card.Groups[1].StartIndex != 2 || card.Groups[1].SongCount != 1 ||
		card.Groups[2].StartIndex != 3 || card.Groups[2].SongCount != 0 ||
		card.Groups[3].StartIndex != 3 {
		t.Fatalf("分组切片=%+v", card.Groups)
	}
	if len(card.Groups[0].Preview) != 2 || card.Groups[0].Preview[0].ID != "1" {
		t.Errorf("preview=%+v", card.Groups[0].Preview)
	}
	if card.Groups[0].CoverURL != "http://c.example/240.jpg" {
		t.Errorf("cover=%q", card.Groups[0].CoverURL)
	}
	if card.Groups[0].Color != "#fff" {
		t.Errorf("color=%q", card.Groups[0].Color)
	}
	if card.Groups[1].CoverURL != "http://c.example/p.png" {
		t.Errorf("cover 回退失败=%q", card.Groups[1].CoverURL)
	}
	if card.Count == nil || *card.Count != 4 {
		t.Errorf("count=%v", card.Count)
	}
	if len(card.Items) != 0 {
		t.Errorf("items=%v", card.Items)
	}
	var provider map[string]any
	if err := json.Unmarshal(card.ProviderExtension, &provider); err != nil {
		t.Fatal(err)
	}
	if provider["keep_me"] != "x" {
		t.Errorf("provider=%v", provider)
	}
	for _, consumed := range []string{"song_list", "tag_list"} {
		if _, ok := provider[consumed]; ok {
			t.Errorf("已消费键 %s 仍在 provider_extension: %v", consumed, provider)
		}
	}
	var groupProvider map[string]any
	if err := json.Unmarshal(card.Groups[0].ProviderExtension, &groupProvider); err != nil {
		t.Fatal(err)
	}
	if _, ok := groupProvider["song_list"]; ok {
		t.Errorf("分组 provider 不应含 song_list")
	}
	if groupProvider["label_name"] != "流行" {
		t.Errorf("分组 provider=%v", groupProvider)
	}
}

func TestConvertRejectsNonObjectSongRow(t *testing.T) {
	if _, err := Convert(3001, []byte(`{"status":1,"error_code":0,"data":{"song_list":[[]]}}`)); err == nil {
		t.Fatal("非对象歌曲行应解码失败（serde Vec<Song> 严格）")
	}
}

func TestConvert3101DateDescription(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"card_info":{"card_title":"热歌","start_day":"10月25日","end_day":"11月23日"},"song_list":[]}}`)
	card, err := Convert(3101, raw)
	if err != nil {
		t.Fatal(err)
	}
	if card.Description != "10月25日 — 11月23日" {
		t.Fatalf("description=%q", card.Description)
	}
}

func TestConvert3107UsesListAndDropsIt(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"card_info":{"song_name":"AI"},"list":[{"mixsongid":"5","songname":"E","audio_info":{"hash":"H5"}}],"song_count":1}}`)
	card, err := Convert(3107, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Songs) != 1 || card.Songs[0].Title != "E" {
		t.Fatalf("songs=%+v", card.Songs)
	}
	var provider map[string]any
	if err := json.Unmarshal(card.ProviderExtension, &provider); err != nil {
		t.Fatal(err)
	}
	if _, ok := provider["list"]; ok {
		t.Fatalf("list 应被消费: %v", provider)
	}
}

func TestConvert3102GroupFromInfo(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"card_info":{"label_id":"7","label_name":"标签歌单"},"song_list":[{"mixsongid":"1","songname":"A","audio_info":{"hash":"H1"}}]}}`)
	card, err := Convert(3102, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Groups) != 1 || card.Groups[0].SongCount != 1 || card.Groups[0].Title != "标签歌单" {
		t.Fatalf("groups=%+v", card.Groups)
	}
}

func TestDataBusinessAndEnvelopeFailures(t *testing.T) {
	if _, err := Data([]byte(`not json`)); err == nil {
		t.Fatal("坏 JSON 应失败")
	}
	_, err := Data([]byte(`{"status":0,"error_code":42}`))
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 42 {
		t.Fatalf("business=%+v", err)
	}
	// status 缺失/非对象按 0 处理 → status=0 & code=0 仍判业务失败。
	for _, raw := range []string{`[]`, `null`, `{"error_code":0}`} {
		if _, err := Data([]byte(raw)); err == nil {
			t.Errorf("%s 应判业务失败", raw)
		}
	}
	// error_code 缺失时回退 errcode（errcode 信封）。
	if _, err := Data([]byte(`{"status":1,"errcode":3}`)); err == nil {
		t.Fatal("errcode 非零应失败")
	}
	data, err := Data([]byte(`{"status":1,"errcode":0,"data":{"x":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if object, ok := data.(map[string]any); !ok || object["x"] != json.Number("1") {
		t.Fatalf("data=%v", data)
	}
}
