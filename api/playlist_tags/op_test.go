package playlist_tags

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	ep   apiutil.Endpoint
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.ep = ep
	return c.raw, c.err
}

func TestExecuteAssembly(t *testing.T) {
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0,"data":[{"tag_id":"1","tag_name":"语种","parent_id":"0","sort":"1","son":[]}]}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("结果不符: %+v", got)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/pubsongs/v1/get_tags_by_type" || ep.Method != "POST" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if len(ep.Router) != 0 || len(ep.Params) != 0 {
		t.Fatalf("不应带 Router/Params: %+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["tag_type"] != "collection" || body["source"] != float64(3) || body["tag_id"] != float64(0) {
		t.Fatalf("body 不符: %v", body)
	}
}

func TestExecutePropagatesTransportError(t *testing.T) {
	boom := apierr.New(apierr.KindTransport, "网络请求失败")
	c := &recordedClient{err: boom}
	_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{})
	if err != boom {
		t.Fatalf("应透传传输错误: %v", err)
	}
}
