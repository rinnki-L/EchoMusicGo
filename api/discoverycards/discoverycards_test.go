package discoverycards

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apiutil"
)

func testIdentity() apiutil.Identity {
	return apiutil.Identity{MID: "test-mid", DFID: "test-dfid"}
}

// 对齐 discovery_cards.rs:427-458：每张卡签名覆盖精确 body，特殊形状正确。
func TestConceptChildrenSignFixedIdentityExactBodyAndSpecialShapes(t *testing.T) {
	id := testIdentity()
	q := Query{}
	for _, c := range cards {
		sub, err := Build(c.ID, q, id, 123456)
		if err != nil {
			t.Fatalf("build %d: %v", c.ID, err)
		}
		if sub.Module != c.Module {
			t.Fatalf("module %d: %q", c.ID, sub.Module)
		}
		if sub.Params["appid"] != "3116" || sub.Params["clientver"] != "11621" || sub.Params["clienttime"] != "123456" {
			t.Fatalf("common params %d: %v", c.ID, sub.Params)
		}
		sig := sub.Params["signature"]
		signed := map[string]string{}
		for k, v := range sub.Params {
			if k != "signature" {
				signed[k] = v
			}
		}
		if sig != apiutil.SignatureAndroid(signed, sub.Body) {
			t.Fatalf("signature %d", c.ID)
		}
		if c.ID == 3103 {
			if _, ok := sub.Params["card_id"]; ok {
				t.Fatal("3103 tag preview must not carry card_id")
			}
			if _, ok := sub.Params["pagesize"]; ok {
				t.Fatal("3103 tag preview must not carry pagesize")
			}
		}
		if c.ID == 3107 {
			var body map[string]any
			_ = json.Unmarshal(sub.Body, &body)
			if body["source"].(float64) != 2 || body["pagesize"].(float64) != 30 {
				t.Fatalf("3107 body: %v", body)
			}
			if _, ok := sub.Params["area_code"]; ok {
				t.Fatal("3107 must not carry area_code")
			}
			if len(sub.Params) != 7 {
				t.Fatalf("3107 params: %v", sub.Params)
			}
		}
	}
	for _, removed := range []uint32{3104, 3105, 3106, 9999} {
		if _, ok := Module(removed); ok {
			t.Fatalf("module %d should be unknown", removed)
		}
		if _, err := Build(removed, q, id, 1); err == nil {
			t.Fatalf("build %d should fail", removed)
		}
	}
}

// 对齐 discovery_cards.rs:459-491：3103 detail 走单卡；3107 数字分页。
func TestSelectedStyleFeedUsesSingleCardAndAINumericPages(t *testing.T) {
	id := testIdentity()
	ps := uint32(30)
	q := Query{CardID: 3103, Detail: true, TagID: "9", PageSize: &ps}
	sub, err := Build(3103, q, id, 123456)
	if err != nil {
		t.Fatal(err)
	}
	if sub.Path != "/youth/v1/song/single_card_recommend" {
		t.Fatalf("path: %s", sub.Path)
	}
	if sub.Params["card_id"] != "3103" {
		t.Fatalf("card_id: %v", sub.Params)
	}
	var body map[string]any
	_ = json.Unmarshal(sub.Body, &body)
	if body["tagid"] != "9" {
		t.Fatalf("tagid: %v", body)
	}

	page := uint32(2)
	q = Query{Page: &page, PageSize: &ps}
	sub, err = Build(3107, q, id, 123456)
	if err != nil {
		t.Fatal(err)
	}
	var aiBody map[string]any
	_ = json.Unmarshal(sub.Body, &aiBody)
	if aiBody["page"].(float64) != 2 || aiBody["pagesize"].(float64) != 30 || aiBody["source"].(float64) != 2 {
		t.Fatalf("3107 body: %v", aiBody)
	}
}

// 对齐 discovery_cards.rs:492-502：未知歌曲字段保留，convert_song 应用歌名回退。
func TestUnknownSongFieldsSurvive(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"song_list":[{"mixsongid":"41","ori_audio_name":"Title","suffix_audio_name":"Live","extra_fact":{"value":7},"audio_info":{"hash":"H","filesize_320":123}}]}}`)
	card, err := Convert(3001, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Songs) != 1 {
		t.Fatalf("songs: %+v", card.Songs)
	}
	if card.Songs[0].Title != "Title (Live)" {
		t.Fatalf("title: %q", card.Songs[0].Title)
	}
	if card.Songs[0].Hash != "H" {
		t.Fatalf("hash: %q", card.Songs[0].Hash)
	}
	ext, _ := json.Marshal(card.Songs[0].Metadata.ProviderExtension)
	if !containsJSON(ext, "extra_fact") {
		t.Fatalf("provider extension lost: %s", ext)
	}
}

// 3103：tag_list 分组展开为 songs，组预览取前 3 首；provider_extension 剔除
// song_list / tag_list。
func TestConvertStyleGroups(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{
	  "card_info":{"card_title":"风格"},
	  "tag_list":[{"label_id":5,"label_name":"摇滚","label_desc":"热","cover_pic":"http://c/{size}.png",
	    "song_list":[{"mixsongid":"1","songname":"A"},{"mixsongid":"2","songname":"B"},{"mixsongid":"3","songname":"C"},{"mixsongid":"4","songname":"D"}]}],
	  "song_list":[]}}`)
	card, err := Convert(3103, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Songs) != 4 {
		t.Fatalf("songs: %d", len(card.Songs))
	}
	if len(card.Groups) != 1 {
		t.Fatalf("groups: %+v", card.Groups)
	}
	g := card.Groups[0]
	if g.Title != "摇滚" || g.SongCount != 4 || g.StartIndex != 0 {
		t.Fatalf("group: %+v", g)
	}
	if len(g.Preview) != 3 || g.Preview[0].Title != "A" {
		t.Fatalf("preview: %+v", g.Preview)
	}
	if g.CoverURL != "http://c/240.png" {
		t.Fatalf("cover: %q", g.CoverURL)
	}
	ext := card.ProviderExtension.(map[string]any)
	if _, ok := ext["tag_list"]; ok {
		t.Fatal("provider_extension must drop tag_list")
	}
	if _, ok := ext["song_list"]; ok {
		t.Fatal("provider_extension must drop song_list")
	}
}

// 3102：card_info 带 label_name 时生成单组，起始 0，数量为全部歌曲。
func TestConvertTagPreviewGroup(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{
	  "card_info":{"card_title":"标签","label_name":"标签A","label_desc":"d","label_id":3},
	  "song_list":[{"mixsongid":"1","songname":"A"},{"mixsongid":"2","songname":"B"}]}}`)
	card, err := Convert(3102, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Groups) != 1 || card.Groups[0].SongCount != 2 || card.Groups[0].Title != "标签A" {
		t.Fatalf("groups: %+v", card.Groups)
	}
}

func TestRecommendRejectsEmpty(t *testing.T) {
	c := &fakeDC{}
	if _, err := Recommend(context.Background(), c, testIdentity(), Query{Cards: []uint32{}}); err == nil {
		t.Fatal("empty cards should fail")
	}
}

func TestRecommendIDsDefault(t *testing.T) {
	ids := recommendIDs(Query{})
	if len(ids) != len(cards)-1 { // 3007 被排除（source_mixsong 为空）
		t.Fatalf("default ids: %v", ids)
	}
	for _, id := range ids {
		if id == 3007 {
			t.Fatal("3007 should be excluded by default")
		}
	}
	ids = recommendIDs(Query{SourceMixsong: "x"})
	if len(ids) != len(cards) {
		t.Fatalf("with source_mixsong: %d", len(ids))
	}
	ids = recommendIDs(Query{Cards: "3001,3001,9999,3107"})
	if len(ids) != 2 || ids[0] != 3001 || ids[1] != 3107 {
		t.Fatalf("dedup: %v", ids)
	}
}

func TestRecommendBatchesAndParses(t *testing.T) {
	c := &fakeDC{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"responses":[
		  {"module":"y_song_module_1","body":"{\"status\":1,\"data\":{\"song_list\":[]}}"},
		  {"module":"y_hot","body":"{}"}],"extra":"keep"}}`),
	}}
	res, err := Recommend(context.Background(), c, testIdentity(), Query{Cards: []uint32{3001, 3101}, Parse: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.BatchCount != 1 {
		t.Fatalf("batch_count: %d", res.BatchCount)
	}
	if len(res.Responses) != 2 {
		t.Fatalf("responses: %+v", res.Responses)
	}
	if res.Extra["extra"] != "keep" {
		t.Fatalf("extra: %v", res.Extra)
	}
	child := res.Responses[0].(map[string]any)
	if _, ok := child["body"].(map[string]any); !ok {
		t.Fatalf("child body not parsed: %T", child["body"])
	}
	ep := c.eps[0]
	if ep.Path != "/card/v1/pxy/youth_recommend" {
		t.Fatalf("path: %s", ep.Path)
	}
	signed := map[string]string{}
	for k, v := range ep.Params {
		if k != "signature" {
			signed[k] = v
		}
	}
	if ep.Params["signature"] != apiutil.SignatureAndroid(signed, ep.Body) {
		t.Fatal("proxy signature mismatch")
	}
}

type fakeDC struct {
	responses [][]byte
	idx       int
	eps       []apiutil.Endpoint
}

func (f *fakeDC) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	body := f.responses[f.idx]
	f.idx++
	return body, nil
}

func containsJSON(b []byte, needle string) bool {
	return len(b) > 0 && json.Valid(b) && indexOf(string(b), needle) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// RecommendResult 的 JSON 形状必须与上游一致：未建模字段在顶层，
// responses/batch_count/remaining 也在顶层，且空数组不为 null。
func TestRecommendResultJSONShape(t *testing.T) {
	res := RecommendResult{
		Responses:  nil,
		BatchCount: 2,
		Remaining:  nil,
		Extra:      map[string]any{"extra": "keep", "provider_error": map[string]any{"code": 1}},
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["extra"] != "keep" {
		t.Fatalf("extra 未在顶层: %v", m)
	}
	if _, ok := m["provider_extension"]; ok {
		t.Fatalf("不应再嵌套 provider_extension: %v", m)
	}
	if m["batch_count"].(float64) != 2 {
		t.Fatalf("batch_count=%v", m["batch_count"])
	}
	if got, ok := m["responses"].([]any); !ok || len(got) != 0 {
		t.Fatalf("responses 应为 []，实际 %#v", m["responses"])
	}
	if got, ok := m["remaining"].([]any); !ok || len(got) != 0 {
		t.Fatalf("remaining 应为 []，实际 %#v", m["remaining"])
	}
}
