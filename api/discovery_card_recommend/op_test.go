package discovery_card_recommend

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestExecuteProxiesYouthRecommend(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"responses":[]}}`)}
	raw, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{Cards: []uint32{3001}})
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
	if ep.Params["clientver"] != "11621" || ep.Params["appid"] != "3116" ||
		ep.Params["card_size"] != "3" || ep.Params["card_rank"] != "3001" {
		t.Fatalf("params=%v", ep.Params)
	}
	if ep.Params["signature"] == "" {
		t.Fatal("缺 signature")
	}
	unsigned := map[string]string{}
	for key, value := range ep.Params {
		if key != "signature" {
			unsigned[key] = value
		}
	}
	if want := apiutil.SignatureAndroid(unsigned, ep.Body); ep.Params["signature"] != want {
		t.Fatalf("signature=%q，期望 %q", ep.Params["signature"], want)
	}
	var proxy struct {
		Requests []json.RawMessage `json:"requests"`
	}
	if err := json.Unmarshal(ep.Body, &proxy); err != nil {
		t.Fatal(err)
	}
	if len(proxy.Requests) != 1 {
		t.Fatalf("requests=%d", len(proxy.Requests))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("返回不是 JSON: %v", err)
	}
	if out["batch_count"] != float64(1) {
		t.Fatalf("batch_count=%v", out["batch_count"])
	}
}

func TestExecuteRejectsEmptyCardsWithoutRequest(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{Cards: []uint32{3104}}); err == nil {
		t.Fatal("未知卡片应报输入错误")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求")
	}
}

func TestExecutePropagatesBusinessError(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":7}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{Cards: []uint32{3001}}); err == nil {
		t.Fatal("业务失败应透传")
	}
}
