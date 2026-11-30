package discoverycards

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/apiutil"
)

func testIdentity() apiutil.Identity {
	return apiutil.Identity{MID: "test-mid", DFID: "test-dfid", UserID: 7, Token: "tok"}
}

func paramsWithoutSignature(params map[string]string) map[string]string {
	out := make(map[string]string, len(params))
	for key, value := range params {
		if key != "signature" {
			out[key] = value
		}
	}
	return out
}

func TestBuildSignsExactBodyAndQuery(t *testing.T) {
	identity := testIdentity()
	q := Query{}
	for _, card := range cards {
		sub, err := Build(card.id, q, identity, 123456)
		if err != nil {
			t.Fatalf("card %d: %v", card.id, err)
		}
		if sub.Module != card.module {
			t.Errorf("card %d module=%q，期望 %q", card.id, sub.Module, card.module)
		}
		parsedURL := strings.TrimPrefix(sub.URL, gatewayURL)
		if !strings.HasPrefix(parsedURL, "/") {
			t.Fatalf("card %d url=%q", card.id, sub.URL)
		}
		params := sub.params
		if params["appid"] != "3116" || params["clientver"] != "11621" || params["clienttime"] != "123456" {
			t.Errorf("card %d params=%v", card.id, params)
		}
		if params["mid"] != "test-mid" || params["dfid"] != "test-dfid" || params["userid"] != "7" ||
			params["token"] != "tok" || params["uuid"] != "-" {
			t.Errorf("card %d 身份参数=%v", card.id, params)
		}
		want := apiutil.SignatureAndroid(paramsWithoutSignature(params), []byte(sub.Body))
		if params["signature"] != want {
			t.Errorf("card %d signature=%q，期望 %q", card.id, params["signature"], want)
		}
		if card.id == 3103 {
			if _, ok := params["card_id"]; ok {
				t.Errorf("3103 tag 形态不应带 card_id")
			}
			if _, ok := params["pagesize"]; ok {
				t.Errorf("3103 tag 形态不应带 pagesize")
			}
			if !strings.HasSuffix(sub.path, "/youth/v1/song/tag_card_recommend") {
				t.Errorf("3103 path=%q", sub.path)
			}
		}
		if card.id == 3107 {
			var body map[string]any
			if err := json.Unmarshal([]byte(sub.Body), &body); err != nil {
				t.Fatal(err)
			}
			if body["source"] != float64(1) || body["pagesize"] != float64(6) || body["page"] != float64(1) {
				t.Errorf("3107 body=%v", body)
			}
		}
	}
}

func TestBuildSelectedStyleFeedAndAIPages(t *testing.T) {
	identity := testIdentity()
	sub, err := Build(3103, Query{CardID: 3103, Detail: true, TagID: "9", PageSize: uint32Ptr(30)}, identity, 1)
	if err != nil {
		t.Fatal(err)
	}
	if sub.path != "/youth/v1/song/single_card_recommend" || sub.params["card_id"] != "3103" {
		t.Fatalf("path=%q params=%v", sub.path, sub.params)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(sub.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body["tagid"] != "9" {
		t.Fatalf("body=%v", body)
	}
	sub, err = Build(3107, Query{Page: uint32Ptr(2), PageSize: uint32Ptr(30)}, identity, 1)
	if err != nil {
		t.Fatal(err)
	}
	var ai map[string]any
	if err := json.Unmarshal([]byte(sub.Body), &ai); err != nil {
		t.Fatal(err)
	}
	if ai["page"] != float64(2) || ai["pagesize"] != float64(30) || ai["source"] != float64(1) {
		t.Fatalf("ai body=%v", ai)
	}
}

func TestBuildRejectsUnknownCard(t *testing.T) {
	for _, id := range []uint32{3104, 3105, 3106, 9999} {
		if _, ok := Module(id); ok {
			t.Errorf("%d 不应是已知卡片", id)
		}
		if _, err := Build(id, Query{}, testIdentity(), 1); err == nil {
			t.Errorf("%d 应报输入错误", id)
		}
	}
}

type fakeClient struct {
	raw       []byte
	responses [][]byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	index := len(f.endpoints) - 1
	if index < len(f.responses) {
		return f.responses[index], nil
	}
	return f.raw, nil
}

func TestRecommendAssemblesProxyAndKeepsResponses(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"responses":[{"module":"y_song_module_1","body":"{\"a\":1}"}]}}`)}
	raw, err := Recommend(context.Background(), c, testIdentity(), Query{Cards: []uint32{3001}, Parse: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/card/v1/pxy/youth_recommend" || ep.Method != "POST" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Headers["User-Agent"] != discoveryUA || ep.Headers["Content-Type"] != discoveryType {
		t.Fatalf("headers=%v", ep.Headers)
	}
	if ep.Params["card_size"] != "3" || ep.Params["card_rank"] != "3001" {
		t.Fatalf("params=%v", ep.Params)
	}
	want := apiutil.SignatureAndroid(paramsWithoutSignature(ep.Params), ep.Body)
	if ep.Params["signature"] != want {
		t.Fatalf("signature=%q，期望 %q", ep.Params["signature"], want)
	}
	if _, ok := ep.Params["area_code"]; ok {
		t.Fatalf("代理层不应带 area_code: %v", ep.Params)
	}
	var body struct {
		Requests []SubRequest `json:"requests"`
	}
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Requests) != 1 || body.Requests[0].Module != "y_song_module_1" ||
		!strings.HasPrefix(body.Requests[0].URL, gatewayURL+"/youth/v1/song/single_card_recommend?") {
		t.Fatalf("requests=%+v", body.Requests)
	}

	var output map[string]any
	if err := json.Unmarshal(raw, &output); err != nil {
		t.Fatal(err)
	}
	responses, ok := output["responses"].([]any)
	if !ok || len(responses) != 1 {
		t.Fatalf("responses=%v", output["responses"])
	}
	child := responses[0].(map[string]any)
	if _, ok := child["body"].(map[string]any); !ok {
		t.Fatalf("parse=true 时 body 应解析成对象: %v", child["body"])
	}
	if output["batch_count"] != float64(1) {
		t.Fatalf("batch_count=%v", output["batch_count"])
	}
	if remaining, ok := output["remaining"].([]any); !ok || len(remaining) != 0 {
		t.Fatalf("remaining=%v", output["remaining"])
	}
}

func TestRecommendFullUsesListenBatches(t *testing.T) {
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"responses":[{"module":"y_song_module_1"}]}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"responses":[{"module":"y_song_module_32"}]}}`),
	}}
	if _, err := Recommend(context.Background(), c, testIdentity(), Query{Cards: []uint32{3001, 3032}, Full: true}); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("full 应补第二轮，实际 %d 次", len(c.endpoints))
	}
	if c.endpoints[1].Path != "/card/v1/pxy/listen" {
		t.Fatalf("第二轮 path=%q", c.endpoints[1].Path)
	}
	if _, ok := c.endpoints[1].Params["card_size"]; ok {
		t.Fatalf("listen 轮不应带 card_size: %v", c.endpoints[1].Params)
	}
}

func TestRecommendRejectsEmptyCards(t *testing.T) {
	c := &fakeClient{}
	if _, err := Recommend(context.Background(), c, testIdentity(), Query{Cards: []uint32{3104}}); err == nil {
		t.Fatal("未知卡片应报输入错误")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求")
	}
}

func TestFetchSingleForcesTagMode(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, err := FetchSingle(context.Background(), c, testIdentity(), Query{CardID: 3001, Detail: true, TagID: "9"}, uint32Ptr(3103)); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/youth/v1/song/tag_card_recommend" {
		t.Fatalf("path=%q", ep.Path)
	}
	if _, ok := ep.Params["card_id"]; ok {
		t.Fatalf("tag 固定模式不应带 card_id: %v", ep.Params)
	}
}

func uint32Ptr(v uint32) *uint32 { return &v }
