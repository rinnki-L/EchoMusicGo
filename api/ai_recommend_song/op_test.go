package ai_recommend_song

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apiutil"
)

type fakeDiscovery struct {
	raw  []byte
	eps  []apiutil.Endpoint
	last []byte
}

func (f *fakeDiscovery) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	f.last = ep.Body
	return f.raw, nil
}

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"card_info":{"card_title":"猜你喜欢","card_id":9},
	  "list":[{"mixsongid":"1001","songname":"歌","author_name":"歌手","extra_fact":{"v":7},
	    "album_info":{"album_id":"9","album_name":"专辑","sizable_cover":"http://c/{size}.jpg"},
	    "audio_info":{"hash":"H","hash_128":"H128","hash_320":"H320","timelength":200000,"privilege":8,
	      "privilege_128":4,"bitrate":128,"filesize_320":123}}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.CardInfo == nil || got.CardInfo.CardTitle != "猜你喜欢" || got.CardInfo.CardID == nil || *got.CardInfo.CardID != 9 {
		t.Fatalf("card_info: %+v", got.CardInfo)
	}
	if len(got.Songs) != 1 {
		t.Fatalf("songs: %+v", got.Songs)
	}
	s := got.Songs[0]
	if s.ID != "1001" || s.Title != "歌" || s.Hash != "H" {
		t.Fatalf("song summary: %+v", s.SongSummary)
	}
	// 10 档资源（含 trans_param ogg 之外的 10 档固定位）。
	if len(s.Metadata.Resources) < 10 {
		t.Fatalf("resources: %d", len(s.Metadata.Resources))
	}
	// provider_extension 保留未知字段。
	var ext map[string]any
	if err := json.Unmarshal(s.Metadata.ProviderExtension, &ext); err != nil {
		t.Fatalf("provider extension: %v", err)
	}
	if ext["extra_fact"] == nil {
		t.Fatalf("extra_fact missing: %v", ext)
	}
	// 已映射字段必须从 provider_extension 删除，不能在扩展里重复一遍。
	for _, key := range []string{"mixsongid", "songname", "author_name", "authors"} {
		if _, ok := ext[key]; ok {
			t.Fatalf("已映射键 %q 仍留在 provider_extension: %v", key, ext)
		}
	}
	audio := ext["audio_info"].(map[string]any)
	if _, ok := audio["hash"]; ok {
		t.Fatalf("audio_info.hash 应已删除: %v", audio)
	}
	if _, ok := audio["filesize_320"]; ok {
		t.Fatalf("audio_info.filesize_320 应已删除: %v", audio)
	}
	album := ext["album_info"].(map[string]any)
	if _, ok := album["album_name"]; ok {
		t.Fatalf("album_info.album_name 应已删除: %v", album)
	}
}

// 所有顶层字段都映射后 provider_extension 返回 nil，而不是整首原始对象。
func TestProviderExtensionDropsMappedOnly(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[
	  {"mixsongid":"7","songname":"歌"}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Songs[0].Metadata.ProviderExtension != nil {
		t.Fatalf("全映射对象应返回 nil，实际 %s", got.Songs[0].Metadata.ProviderExtension)
	}
}

// 免费听列表自带 convert 用 Song::convert（不回退歌名），与 convert_song 不同。
func TestConvertNoTitleFallback(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[
	  {"mixsongid":"7","ori_audio_name":"原名","suffix_audio_name":"Live","audio_info":{"hash":"H"}}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Songs[0].Title != "" {
		t.Fatalf("free-listen list must not fall back title, got %q", got.Songs[0].Title)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeDiscovery{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	id := apiutil.Identity{UserID: 42, Token: "t", MID: "m", DFID: "d"}
	if _, err := Execute(context.Background(), c, id, Query{}); err != nil {
		t.Fatal(err)
	}
	ep := c.eps[0]
	if ep.Path != "/concepts/v1/ai/recommend_song" || ep.Method != "POST" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if ep.Headers["User-Agent"] != "Android16-1070-11621-130-0-AIRecommendSong" {
		t.Fatalf("ua: %q", ep.Headers["User-Agent"])
	}
	// 默认 page=1/pagesize=30/source=2，body 带 userid/apiver。
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["page"].(float64) != 1 || body["pagesize"].(float64) != 30 || body["source"].(float64) != 2 {
		t.Fatalf("body defaults: %v", body)
	}
	if body["userid"].(float64) != 42 || body["apiver"].(float64) != 2 {
		t.Fatalf("body identity: %v", body)
	}
	// 签名覆盖精确 body，且未注入 userid/token query。
	signed := map[string]string{}
	for k, v := range ep.Params {
		if k != "signature" {
			signed[k] = v
		}
	}
	if ep.Params["signature"] != apiutil.SignatureAndroid(signed, ep.Body) {
		t.Fatal("signature mismatch")
	}
	if _, ok := ep.Params["userid"]; ok {
		t.Fatal("params must not carry userid")
	}
	if len(ep.Params) != 7 {
		t.Fatalf("params count: %v", ep.Params)
	}
}

func TestExecuteSourceOneAnonymous(t *testing.T) {
	c := &fakeDiscovery{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 42}, Query{Source: 1}); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(c.eps[0].Body, &body)
	if body["source"].(float64) != 1 {
		t.Fatalf("source: %v", body)
	}
	if _, ok := body["userid"]; ok {
		t.Fatalf("source 1 must not include userid: %v", body)
	}
}
