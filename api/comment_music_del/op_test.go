package comment_music_del

import (
	"context"
	"testing"

	"probe/api/commentwrite"
	"probe/apiutil"
)

type fakeClient struct {
	commentRaw []byte
	commentEp  apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return nil, nil
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.commentEp = ep
	return f.commentRaw, nil
}

func TestExecuteDeletesWithGet(t *testing.T) {
	c := &fakeClient{commentRaw: []byte(`{"status":1,"err_code":0}`)}
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "m", DFID: "d"}
	ack, err := Execute(context.Background(), c, id, commentwrite.Query{ID: "123", CommentID: "cid-9", ThreadID: "tid-9"})
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if c.commentEp.Method != "GET" || c.commentEp.Params["r"] != "commentsv2/delcomment" ||
		c.commentEp.Params["cid"] != "cid-9" || c.commentEp.Params["childrenid"] != "123" {
		t.Fatalf("endpoint=%+v", c.commentEp)
	}
}
