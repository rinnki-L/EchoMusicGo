package comment_music_send

import (
	"context"
	"testing"

	"probe/api/comment"
	"probe/api/commentwrite"
	"probe/apiutil"
)

type fakeClient struct {
	endpointRaw []byte
	commentRaw  []byte
	commentEp   apiutil.Endpoint
	commentCall int
}

func (f *fakeClient) RequestEndpoint(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return f.endpointRaw, nil
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.commentCall++
	f.commentEp = ep
	return f.commentRaw, nil
}

func TestExecuteSetsMusicResource(t *testing.T) {
	list := []byte(`{"status":1,"err_code":0,"childrenid":"999","count":1,"list":[{"special_child_id":"999","special_child_name":"歌名","content":"x"}]}`)
	c := &fakeClient{endpointRaw: list, commentRaw: []byte(`{"status":1,"err_code":0}`)}
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "m", DFID: "d"}
	mix := uint64(777)
	ack, err := Execute(context.Background(), c, id, commentwrite.Query{MixSongID: &mix, Content: "好听"})
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if c.commentEp.Params["code"] != comment.ResourceCodeMusic || c.commentEp.Params["r"] != "commentsv3/add" {
		t.Fatalf("params=%v", c.commentEp.Params)
	}
	if c.commentEp.Params["childrenid"] != "999" || c.commentEp.Params["childrenname"] != "歌名" {
		t.Fatalf("music 解析未回填: %v", c.commentEp.Params)
	}
}
