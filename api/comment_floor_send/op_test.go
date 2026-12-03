package comment_floor_send

import (
	"context"
	"testing"

	"probe/api/comment"
	"probe/api/commentwrite"
	"probe/apiutil"
)

type fakeClient struct {
	writeRaw []byte
	writeEp  apiutil.Endpoint
	calls    int
}

func (f *fakeClient) RequestEndpoint(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	f.calls++
	return nil, nil
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls++
	f.writeEp = ep
	return f.writeRaw, nil
}

// 防的回归：楼层回复走成主评论（commentsv3/add），或丢了 tid/pid。
func TestExecuteUsesReplyRoute(t *testing.T) {
	c := &fakeClient{writeRaw: []byte(`{"status":1,"err_code":0}`)}
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "m", DFID: "d"}
	q := commentwrite.Query{
		ID: "123", Name: "歌名", Content: "回复", ThreadID: "T1", ParentID: "P1",
	}
	ack, err := Execute(context.Background(), c, id, q)
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if c.calls != 1 {
		t.Fatalf("calls=%d want 1 (Name 已给，不应再读列表)", c.calls)
	}
	if got := c.writeEp.Params["r"]; got != "commentsv2/reply" {
		t.Fatalf("route=%q want commentsv2/reply", got)
	}
	if got := c.writeEp.Params["tid"]; got != "T1" {
		t.Fatalf("tid=%q", got)
	}
	if got := c.writeEp.Params["pid"]; got != "P1" {
		t.Fatalf("pid=%q", got)
	}
	if got := c.writeEp.Params["code"]; got != comment.ResourceCodeMusic {
		t.Fatalf("resource code=%q want music", got)
	}
}
