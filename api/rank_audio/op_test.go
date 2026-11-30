package rank_audio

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

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestExecuteEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"songlist":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{RankID: 888}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/openapi/kmr/v2/rank/audio" ||
		ep.Method != "POST" || ep.Router != "" || ep.Headers["kg-tid"] != "369" {
		t.Fatalf("endpoint=%+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{
		"show_portrait_mv": 1, "show_type_total": 1, "filter_original_remarks": 1,
		"area_code": 1, "pagesize": 100, "rank_cid": 0, "type": 1, "page": 1, "rank_id": 888,
	}
	for key, value := range want {
		if body[key] != value {
			t.Errorf("body[%s]=%v，期望 %v", key, body[key], value)
		}
	}
}

func TestExecuteRejectsZeroRank(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{}); err == nil {
		t.Fatal("rank_id=0 应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("校验失败不应发请求")
	}
}
