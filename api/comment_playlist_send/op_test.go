package comment_playlist_send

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

// 防的回归：playlist_send 误用 album/music 的 resource code，或丢失歌单侧的
// content_type/tag 参数。
func TestExecuteUsesPlaylistResource(t *testing.T) {
	c := &fakeClient{
		listRaw:  []byte(`{"status":1,"err_code":0,"childrenid":"777","count":1,"list":[{"special_child_id":"777","special_child_name":"歌单名","content":"x"}]}`),
		writeRaw: []byte(`{"status":1,"err_code":0}`),
	}
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "m", DFID: "d"}
	ack, err := Execute(context.Background(), c, id, commentwrite.Query{ID: "77", Content: "好听"})
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if got := c.writeEp.Params["code"]; got != comment.ResourceCodePlaylist {
		t.Fatalf("resource code=%q want playlist", got)
	}
	if got := c.writeEp.Params["childrenid"]; got != "77" {
		t.Fatalf("childrenid=%q want query id 77", got)
	}
	if got := c.writeEp.Params["childrenname"]; got != "歌单名" {
		t.Fatalf("childrenname=%q", got)
	}
}
