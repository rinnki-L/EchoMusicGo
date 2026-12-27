package commentwrite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/api/comment"
	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	endpointRaw   []byte
	endpointCalls int
	commentRaw    []byte
	commentEp     apiutil.Endpoint
	commentCalls  int
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, _ apiutil.Endpoint) ([]byte, error) {
	f.endpointCalls++
	return f.endpointRaw, nil
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.commentCalls++
	f.commentEp = ep
	return f.commentRaw, nil
}

func loggedIn() apiutil.Identity {
	return apiutil.Identity{UserID: 9, Token: "tok", MID: "mid", DFID: "dfid", UUID: "-"}
}

var okAck = []byte(`{"status":1,"err_code":0}`)

func TestConvert(t *testing.T) {
	ack, err := Convert(okAck)
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	// status 缺失 → business。
	if _, err := Convert([]byte(`{"err_code":0}`)); err == nil || err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("缺 status 应 business: %v", err)
	}
	// err_code 非 0 → business，message 覆盖。
	_, err = Convert([]byte(`{"status":0,"err_code":30500,"message":"评论含敏感词"}`))
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Code == nil || *apiErr.Code != 30500 || apiErr.Message != "评论含敏感词" {
		t.Fatalf("err=%v", err)
	}
	// msg 回退。
	_, err = Convert([]byte(`{"status":0,"err_code":1,"msg":"稍后再试"}`))
	if err == nil || err.(*apierr.ApiError).Message != "稍后再试" {
		t.Fatalf("msg 回退失败: %v", err)
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeClient{}
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		mode uint8
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{Resource: comment.ResourceAlbum, ID: "1", Name: "n", Content: "x"}, 0, apierr.KindAuthentication},
		{"empty-content", loggedIn(), Query{Resource: comment.ResourceAlbum, ID: "1", Name: "n"}, 0, apierr.KindInput},
		{"long-content", loggedIn(), Query{Resource: comment.ResourceAlbum, ID: "1", Name: "n", Content: strings.Repeat("字", 201)}, 0, apierr.KindInput},
		{"del-no-cid", loggedIn(), Query{Resource: comment.ResourceAlbum, ID: "1"}, 2, apierr.KindInput},
		{"reply-no-tid", loggedIn(), Query{Resource: comment.ResourceAlbum, ID: "1", Name: "n", Content: "x"}, 1, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Execute(context.Background(), c, tc.id, tc.q, tc.mode)
			if err == nil || err.(*apierr.ApiError).Kind != tc.kind {
				t.Fatalf("kind 不符: %v", err)
			}
			if c.commentCalls != 0 || c.endpointCalls != 0 {
				t.Fatal("校验失败不应发请求")
			}
		})
	}
}

func TestExecuteSendAlbum(t *testing.T) {
	c := &fakeClient{commentRaw: okAck}
	q := Query{Resource: comment.ResourceAlbum, ID: "123", Name: "专辑名", Content: "  好听  "}
	ack, err := Execute(context.Background(), c, loggedIn(), q, 0)
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	ep := c.commentEp
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/index.php" || ep.Router != "m.comment.service.kugou.com" || ep.Method != "POST" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Params["r"] != "commentsv3/add" || ep.Params["childrenid"] != "123" ||
		ep.Params["code"] != comment.ResourceCodeAlbum || ep.Params["childrenname"] != "专辑名" {
		t.Fatalf("params=%v", ep.Params)
	}
	if ep.Params["key"] == "" || ep.Params["clienttoken"] != "tok" || ep.Params["kugouid"] != "9" {
		t.Fatalf("proof/token params=%v", ep.Params)
	}
	var body struct {
		Data struct {
			Content string `json:"content"`
			Images  []any  `json:"images"`
		} `json:"data"`
	}
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Content != "好听" || body.Data.Images == nil {
		t.Fatalf("body=%+v", body)
	}
}

func TestExecuteReplyFloor(t *testing.T) {
	c := &fakeClient{commentRaw: okAck}
	q := Query{Resource: comment.ResourceAlbum, ID: "123", Name: "n", ThreadID: "tid-1", ParentID: "pid-1", ReplyUserName: "小明", ReplyContent: "原评", Content: "回复"}
	if _, err := Execute(context.Background(), c, loggedIn(), q, 1); err != nil {
		t.Fatal(err)
	}
	ep := c.commentEp
	if ep.Method != "POST" || ep.Params["r"] != "commentsv2/reply" || len(ep.Body) != 0 {
		t.Fatalf("endpoint=%+v body=%q", ep, ep.Body)
	}
	if ep.Params["content"] != "回复//@小明:原评" || ep.Params["tid"] != "tid-1" ||
		ep.Params["is_t"] != "0" || ep.Params["pid"] != "pid-1" {
		t.Fatalf("reply params=%v", ep.Params)
	}

	// 顶层回复（parent 空）→ is_t=1 pid=0。
	q2 := Query{Resource: comment.ResourceAlbum, ID: "123", Name: "n", ThreadID: "tid-2", Content: "顶层回复"}
	if _, err := Execute(context.Background(), c, loggedIn(), q2, 1); err != nil {
		t.Fatal(err)
	}
	if c.commentEp.Params["is_t"] != "1" || c.commentEp.Params["pid"] != "0" {
		t.Fatalf("顶层回复参数=%v", c.commentEp.Params)
	}
}

func TestExecuteDeleteMusic(t *testing.T) {
	c := &fakeClient{commentRaw: okAck}
	q := Query{Resource: comment.ResourceMusic, ID: "123", CommentID: "cid-1", ThreadID: "tid-1"}
	if _, err := Execute(context.Background(), c, loggedIn(), q, 2); err != nil {
		t.Fatal(err)
	}
	ep := c.commentEp
	if ep.Method != "GET" || ep.Params["r"] != "commentsv2/delcomment" || ep.Params["cid"] != "cid-1" || ep.Params["tid"] != "tid-1" {
		t.Fatalf("delete endpoint=%+v", ep)
	}
	if _, ok := ep.Params["childrenname"]; ok {
		t.Fatal("删除不应带 childrenname")
	}
}

func TestExecuteResolveMusicByName(t *testing.T) {
	list := []byte(`{"status":1,"err_code":0,"childrenid":"999","count":1,"list":[{"special_child_id":"999","special_child_name":"歌曲名","content":"hi","user_name":"u"}]}`)
	c := &fakeClient{endpointRaw: list, commentRaw: okAck}
	mix := uint64(777)
	q := Query{Resource: comment.ResourceMusic, MixSongID: &mix, Content: "不错"}
	if _, err := Execute(context.Background(), c, loggedIn(), q, 0); err != nil {
		t.Fatal(err)
	}
	if c.endpointCalls != 1 {
		t.Fatalf("应先读列表解析: endpointCalls=%d", c.endpointCalls)
	}
	if c.commentEp.Params["childrenid"] != "999" || c.commentEp.Params["childrenname"] != "歌曲名" {
		t.Fatalf("解析结果未回填: %v", c.commentEp.Params)
	}
	var body struct {
		Data struct {
			AlbumAudioID *uint64 `json:"album_audio_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(c.commentEp.Body, &body)
	if body.Data.AlbumAudioID == nil || *body.Data.AlbumAudioID != 777 {
		t.Fatalf("music send 应带 album_audio_id: %s", c.commentEp.Body)
	}
}

func TestExecuteSendWithImages(t *testing.T) {
	c := &fakeClient{commentRaw: okAck}
	image := Attachment{
		URL: "https://cmtimgbssdl.kugou.com/a.jpg", Width: 640, Height: 480, Mark: 1, Scalable: true,
	}
	ack, err := Execute(context.Background(), c, loggedIn(), Query{
		Resource: comment.ResourceAlbum, ID: "123", Name: "专辑名", Images: []Attachment{image},
	}, 0)
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	var body struct {
		Data struct {
			Content string       `json:"content"`
			Images  []Attachment `json:"images"`
		} `json:"data"`
	}
	if err := json.Unmarshal(c.commentEp.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Content != "" || len(body.Data.Images) != 1 || body.Data.Images[0] != image {
		t.Fatalf("body=%+v", body)
	}
}

func TestExecuteRejectsInvalidImages(t *testing.T) {
	valid := Attachment{
		URL: "https://cmtimgbssdl.kugou.com/a.jpg", Width: 1, Height: 1, Mark: 1, Scalable: true,
	}
	cases := []Query{
		{Resource: comment.ResourceAlbum, ID: "1", Name: "n", Content: "x", Images: make([]Attachment, 10)},
		{Resource: comment.ResourceAlbum, ID: "1", Name: "n", Content: "x", Images: []Attachment{{URL: "https://evil.example/a.jpg", Width: 1, Height: 1, Mark: 1, Scalable: true}}},
		{Resource: comment.ResourceAlbum, ID: "1", Name: "n", Content: "x", Images: []Attachment{{URL: valid.URL, Width: 0, Height: 1, Mark: 1, Scalable: true}}},
		{Resource: comment.ResourceAlbum, ID: "1", Name: "n", Content: "x", Images: []Attachment{{URL: valid.URL, Width: 1, Height: 1, Mark: 2, Scalable: true}}},
		{Resource: comment.ResourceAlbum, ID: "1", Name: "n", Content: "x", Images: []Attachment{{URL: valid.URL, Width: 1, Height: 1, Mark: 1, Scalable: false}}},
	}
	c := &fakeClient{}
	for i, q := range cases {
		if _, err := Execute(context.Background(), c, loggedIn(), q, 0); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
			t.Fatalf("case %d should be input: %v", i, err)
		}
	}
	// 回复不能带图。
	if _, err := Execute(context.Background(), c, loggedIn(), Query{
		Resource: comment.ResourceAlbum, ID: "1", Name: "n", ThreadID: "t", Content: "x",
		Images: []Attachment{valid},
	}, 1); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("reply with image should be input: %v", err)
	}
	if c.commentCalls != 0 {
		t.Fatal("invalid images should not send")
	}
}
