package comment_album_send

import (
	"context"
	"testing"

	"probe/api/comment"
	"probe/api/commentwrite"
	"probe/apiutil"
)

type fakeClient struct {
	listRaw  []byte
	writeRaw []byte
	writeEp  apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return f.listRaw, nil
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.writeEp = ep
	return f.writeRaw, nil
}

// 防的回归：album_send 误用 music 的 resource code 或发到 reply 路由。
func TestExecuteUsesAlbumResource(t *testing.T) {
	c := &fakeClient{
		listRaw:  []byte(`{"status":1,"err_code":0,"childrenid":"999","count":1,"list":[{"special_child_id":"999","special_child_name":"专辑名","content":"x"}]}`),
		writeRaw: []byte(`{"status":1,"err_code":0}`),
	}
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "m", DFID: "d"}
	ack, err := Execute(context.Background(), c, id, commentwrite.Query{ID: "42", Content: "好听"})
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if got := c.writeEp.Params["code"]; got != comment.ResourceCodeAlbum {
		t.Fatalf("resource code=%q want album", got)
	}
	if got := c.writeEp.Params["r"]; got != "commentsv3/add" {
		t.Fatalf("route=%q want commentsv3/add", got)
	}
	if got := c.writeEp.Params["childrenid"]; got != "42" {
		t.Fatalf("childrenid=%q want query id 42", got)
	}
	if got := c.writeEp.Params["childrenname"]; got != "专辑名" {
		t.Fatalf("childrenname=%q", got)
	}
}
