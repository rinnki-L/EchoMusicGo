package video_privilege

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"probe/apiutil"
)

type recordedClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 55, Token: "tok", MID: "mid", DFID: "dfid"}
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, id, Query{Hash: "HASH"}); err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/get_video_privilege" ||
		ep.Router != "media.store.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["appid"] != float64(3116) || body["area_code"] != float64(1) || body["behavior"] != "play" ||
		body["clientver"] != float64(11440) || body["vip"] != float64(0) {
		t.Fatalf("固定字段不符: %v", body)
	}
	if body["dfid"] != "dfid" || body["mid"] != "mid" || body["token"] != "tok" || body["userid"] != float64(55) {
		t.Fatalf("身份字段不符: %v", body)
	}
	resource, ok := body["resource"].([]any)
	if !ok || len(resource) != 1 {
		t.Fatalf("resource=%v", body["resource"])
	}
	first, _ := resource[0].(map[string]any)
	if first["hash"] != "HASH" || first["id"] != float64(0) || first["name"] != "" {
		t.Fatalf("resource[0]=%v", first)
	}
}
