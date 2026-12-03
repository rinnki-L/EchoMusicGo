package mv_collect_del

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

// 防的回归：取消收藏误发到 collect（或 User-Agent 用成 Care）。
func TestExecuteUsesCancelEndpoint(t *testing.T) {
	c := &fakeCloud{}
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "m", DFID: "d", UUID: "-"}
	ack, err := Execute(context.Background(), c, id, Query{ID: 42})
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if c.ep.Path != "/v1/cancel_collect" {
		t.Fatalf("path=%q want /v1/cancel_collect", c.ep.Path)
	}
	if ua := c.ep.Headers["User-Agent"]; ua == "" || !contains(ua, "MV/UnCare") {
		t.Fatalf("user-agent=%q", ua)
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
