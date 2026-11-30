package privilege_lite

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

const hashA = "fc4be23b4e972707f36b8a828a93ba8a"
const hashB = "94f1792ced1df89aa68a7939eaf2efca"

func TestExecuteEndpointAndBody(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	album := uint64(7)
	q := Query{Resources: []ResourceQuery{
		{Hash: hashA},
		{Hash: hashB, AlbumID: &album},
	}}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/get_res_privilege/lite" ||
		ep.Router != "media.store.kugou.com" || ep.Method != "POST" {
		t.Fatalf("endpoint=%+v", ep)
	}
	var body struct {
		AppID     int              `json:"appid"`
		Behavior  string           `json:"behavior"`
		Resource  []map[string]any `json:"resource"`
		Qualities []string         `json:"qualities"`
	}
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.AppID != 3116 || body.Behavior != "play" || len(body.Resource) != 2 {
		t.Fatalf("body=%+v", body)
	}
	if body.Resource[0]["hash"] != hashA || body.Resource[0]["album_id"] != float64(0) ||
		body.Resource[0]["type"] != "audio" || body.Resource[0]["page_id"] != float64(0) {
		t.Errorf("resource[0]=%v", body.Resource[0])
	}
	if body.Resource[1]["album_id"] != "7" {
		t.Errorf("album_id 应序列化为字符串: %v", body.Resource[1]["album_id"])
	}
	if len(body.Qualities) != 9 || body.Qualities[0] != "128" || body.Qualities[8] != "multitrack" {
		t.Errorf("qualities=%v", body.Qualities)
	}
}

func TestExecuteLowercasesHash(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	upper := "FC4BE23B4E972707F36B8A828A93BA8A"
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Resources: []ResourceQuery{{Hash: upper}}}); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Resource []map[string]any `json:"resource"`
	}
	_ = json.Unmarshal(c.endpoints[0].Body, &body)
	if body.Resource[0]["hash"] != hashA {
		t.Fatalf("hash 未小写: %v", body.Resource[0]["hash"])
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeClient{}
	album := uint64(0)
	cases := []Query{
		{},
		{Resources: []ResourceQuery{{Hash: "too-short"}}},
		{Resources: []ResourceQuery{{Hash: hashA}, {Hash: "FC4BE23B4E972707F36B8A828A93BA8A"}}},
		{Resources: make([]ResourceQuery, 101)},
	}
	for _, q := range cases {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Errorf("Query=%+v 应报错", q)
		}
	}
	_ = album
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求")
	}
}
