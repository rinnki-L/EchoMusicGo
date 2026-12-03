package mv_collect

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeCloud struct {
	ep apiutil.Endpoint
}

func (f *fakeCloud) RequestCloud(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.ep = ep
	return []byte(`{"status":1,"error_code":0}`), nil
}

// 防的回归：收藏误发到 cancel_collect（或 User-Agent 用成 UnCare）。
func TestExecuteUsesCollectEndpoint(t *testing.T) {
	c := &fakeCloud{}
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "m", DFID: "d", UUID: "-"}
	ack, err := Execute(context.Background(), c, id, Query{ID: 42})
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if c.ep.Path != "/v1/collect" {
		t.Fatalf("path=%q want /v1/collect", c.ep.Path)
	}
	if ua := c.ep.Headers["User-Agent"]; ua == "" || !contains(ua, "MV/Care") || contains(ua, "UnCare") {
		t.Fatalf("user-agent=%q", ua)
	}
	if len(c.ep.Body) == 0 || c.ep.Params["key"] == "" {
		t.Fatalf("加密 body/时间戳 key 缺失: params=%v body=%d", c.ep.Params, len(c.ep.Body))
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
