package services

import (
	"context"
	"testing"

	"probe/api/comment"
	"probe/apiutil"
)

type fakeCommentClient struct {
	endpointRaw []byte
	endpointEp  apiutil.Endpoint
	commentRaw  []byte
	commentEp   apiutil.Endpoint
}

func (f *fakeCommentClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpointEp = ep
	return f.endpointRaw, nil
}

func (f *fakeCommentClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.commentEp = ep
	return f.commentRaw, nil
}

func TestCommentWriteReady(t *testing.T) {
	if _, _, _, err := NewCommentWrite(nil, &fakeCommentClient{}).Comments(context.Background(), comment.ResourceMusic, "1", "HASH", 1, 20); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := loggedInStore(t)
	if _, _, _, err := NewCommentWrite(st, nil).Comments(context.Background(), comment.ResourceMusic, "1", "HASH", 1, 20); err == nil {
		t.Fatal("缺客户端应报错")
	}
}

func TestCommentsMapsMine(t *testing.T) {
	list := []byte(`{"status":1,"err_code":0,"childrenid":"999","count":2,"list":[
		{"id":"c1","user_id":"900001","user_name":"我","content":"我的评论","thread_id":"t1"},
		{"id":"c2","user_id":"42","user_name":"别人","content":"别人的评论","thread_id":"t2"}]}`)
	c := &fakeCommentClient{endpointRaw: list}
	s := NewCommentWrite(loggedInStore(t), c)
	entries, resID, total, err := s.Comments(context.Background(), comment.ResourceMusic, "777", "HASH", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if resID != "999" || total != 2 || len(entries) != 2 {
		t.Fatalf("resID=%q total=%d len=%d", resID, total, len(entries))
	}
	if !entries[0].Mine || entries[1].Mine {
		t.Fatalf("Mine 判定错误: %+v", entries)
	}
	// 歌曲评论 All 默认走上游 comment_music_main 主路径（GET），hash 作为 extdata。
	if c.endpointEp.Method != "GET" || c.endpointEp.Path != "/commentmain/v1/cmtlist" {
		t.Fatalf("music 评论路径=%+v，期望 GET /commentmain/v1/cmtlist", c.endpointEp)
	}
	if got := c.endpointEp.Params["extdata"]; got != "HASH" {
		t.Fatalf("音乐评论 extdata=%q，期望歌曲 hash", got)
	}
}

// TestCommentsAlbumKeepsLegacyPath 断言专辑/歌单评论仍走 legacy POST
// /m.comment.service/v1/cmtlist（上游 comment_album/playlist 的列表协议）。
func TestCommentsAlbumKeepsLegacyPath(t *testing.T) {
	list := []byte(`{"status":1,"err_code":0,"childrenid":"1","count":0,"list":[]}`)
	c := &fakeCommentClient{endpointRaw: list}
	s := NewCommentWrite(loggedInStore(t), c)
	if _, _, _, err := s.Comments(context.Background(), comment.ResourceAlbum, "1", "", 1, 20); err != nil {
		t.Fatal(err)
	}
	if c.endpointEp.Method != "POST" || c.endpointEp.Path != "/m.comment.service/v1/cmtlist" {
		t.Fatalf("album 评论路径=%+v，期望 POST /m.comment.service/v1/cmtlist", c.endpointEp)
	}
}

func TestSendMusicResolves(t *testing.T) {
	list := []byte(`{"status":1,"err_code":0,"childrenid":"999","count":1,"list":[{"special_child_id":"999","special_child_name":"歌名","content":"x"}]}`)
	c := &fakeCommentClient{endpointRaw: list, commentRaw: []byte(`{"status":1,"err_code":0}`)}
	s := NewCommentWrite(loggedInStore(t), c)
	mix := uint64(777)
	ack, err := s.Send(context.Background(), comment.ResourceMusic, "", &mix, "", "好听")
	if err != nil || ack == nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if c.commentEp.Params["childrenid"] != "999" || c.commentEp.Params["childrenname"] != "歌名" {
		t.Fatalf("music 解析未回填: %v", c.commentEp.Params)
	}
}

func TestReplyAndDeleteMapping(t *testing.T) {
	c := &fakeCommentClient{commentRaw: []byte(`{"status":1,"err_code":0}`)}
	s := NewCommentWrite(loggedInStore(t), c)
	if _, err := s.Reply(context.Background(), comment.ResourceMusic, "999", "t1", "p1", "小明", "原评", "歌名", "回复"); err != nil {
		t.Fatal(err)
	}
	if c.commentEp.Params["r"] != "commentsv2/reply" || c.commentEp.Params["tid"] != "t1" || c.commentEp.Params["pid"] != "p1" {
		t.Fatalf("reply params=%v", c.commentEp.Params)
	}
	if _, err := s.Delete(context.Background(), comment.ResourceMusic, "999", "cid", "t1"); err != nil {
		t.Fatal(err)
	}
	if c.commentEp.Method != "GET" || c.commentEp.Params["cid"] != "cid" {
		t.Fatalf("delete endpoint=%+v", c.commentEp)
	}
}
