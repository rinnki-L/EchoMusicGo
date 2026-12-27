package video_url

import (
	"context"
	"net/http"
	"testing"

	"probe/apierr"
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

const validHash = "0123456789abcdef0123456789abcdef"

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{MID: "mid-x", UserID: 42}
	c := &recordedClient{raw: []byte(`{"status":1,"data":{}}`)}
	if _, err := Execute(context.Background(), c, id, Query{Hash: validHash}); err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/interface/index" ||
		ep.Router != "trackermv.kugou.com" || ep.Method != http.MethodGet {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	want := map[string]string{
		"backupdomain": "1", "cmd": "123", "ext": "mp4", "ismp3": "0",
		"hash": validHash, "pid": "1", "type": "1",
		"key": apiutil.TrackerKey(validHash, "mid-x", 42),
	}
	for k, v := range want {
		if ep.Params[k] != v {
			t.Errorf("param %s=%q，期望 %q", k, ep.Params[k], v)
		}
	}
}

func TestExecuteRejectsInvalidHashNoRequest(t *testing.T) {
	c := &recordedClient{raw: []byte(`{"status":1}`)}
	_, err := Execute(context.Background(), c, apiutil.Identity{MID: "m"}, Query{Hash: "short"})
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("err=%v，期望 input", err)
	}
	if c.call != 0 {
		t.Fatal("非法 hash 不应发起请求")
	}
}
