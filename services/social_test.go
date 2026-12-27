package services

// 社交关系编排（关注/粉丝/好友/访客/黑名单/私信）的测试：全走 fake 传输，
// 断言登录门槛、端点路径/传输模式与 DTO 透传。

import (
	"context"
	"errors"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type fakeSocialClient struct {
	calls  []apiutil.Endpoint
	modes  []apiutil.RequestMode
	byPath map[string]string
}

func (c *fakeSocialClient) respond(ep apiutil.Endpoint) ([]byte, error) {
	if c.byPath != nil {
		if s, ok := c.byPath[ep.Path]; ok {
			return []byte(s), nil
		}
	}
	return []byte(`{"status":1,"error_code":0,"data":{"lists":[],"list":[],"items":[]}}`), nil
}

func (c *fakeSocialClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.calls = append(c.calls, ep)
	return c.respond(ep)
}

func (c *fakeSocialClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.calls = append(c.calls, ep)
	c.modes = append(c.modes, mode)
	return c.respond(ep)
}

func TestSocialRequiresLogin(t *testing.T) {
	st := openStore(t) // 无凭证 → 未登录
	c := &fakeSocialClient{}
	svc := NewSocial(st, c)
	ctx := context.Background()
	cases := map[string]func() error{
		"following": func() error { _, err := svc.Following(ctx); return err },
		"fans":      func() error { _, err := svc.Fans(ctx); return err },
		"friends":   func() error { _, err := svc.Friends(ctx); return err },
		"visitors":  func() error { _, err := svc.Visitors(ctx); return err },
		"follow":    func() error { _, err := svc.Follow(ctx, 1); return err },
		"unfollow":  func() error { _, err := svc.Unfollow(ctx, 1); return err },
		"artist":    func() error { _, err := svc.FollowArtist(ctx, 1); return err },
		"blacklist": func() error { _, err := svc.Blacklist(ctx, BlacklistSong, 1, 20); return err },
		"message":   func() error { _, err := svc.SendMessage(ctx, 1, nil, "hi", "me"); return err },
		"messages":  func() error { _, err := svc.Messages(ctx, 1, nil); return err },
	}
	for name, fn := range cases {
		err := fn()
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindAuthentication {
			t.Fatalf("%s: 期望 authentication, got %v", name, err)
		}
	}
	if len(c.calls) != 0 {
		t.Fatalf("未登录不应发请求，calls=%d", len(c.calls))
	}
}

func TestSocialLists(t *testing.T) {
	st := loginStore(t)
	c := &fakeSocialClient{byPath: map[string]string{
		"/v4/follow_list":  `{"status":1,"error_code":0,"data":{"total":1,"lists":[{"userid":42,"nickname":"A"}]}}`,
		"/v2/fans_list":    `{"status":1,"error_code":0,"data":{"lists":[{"userid":43}]}}`,
		"/v1/friends_list": `{"status":1,"error_code":0,"data":{"lists":[]}}`,
		"/v2/get_visitors": `{"status":1,"error_code":0,"data":{"list":[{"userid":44}],"total":1}}`,
	}}
	svc := NewSocial(st, c)
	ctx := context.Background()

	following, err := svc.Following(ctx)
	if err != nil || len(following.Users) != 1 || following.Users[0].UserID != 42 {
		t.Fatalf("Following=%+v err=%v", following, err)
	}
	if _, err := svc.Fans(ctx); err != nil {
		t.Fatalf("Fans: %v", err)
	}
	if _, err := svc.Friends(ctx); err != nil {
		t.Fatalf("Friends: %v", err)
	}
	if _, err := svc.Visitors(ctx); err != nil {
		t.Fatalf("Visitors: %v", err)
	}
	// 访问顺序：follow_list(plain) → fans(plain mode) → friends(mode) → visitors(mode)
	for _, path := range []string{"/v4/follow_list", "/v2/fans_list", "/v1/friends_list", "/v2/get_visitors"} {
		found := false
		for _, ep := range c.calls {
			if ep.Path == path {
				found = true
			}
		}
		if !found {
			t.Fatalf("缺少请求 %s", path)
		}
	}
	if len(c.modes) != 3 {
		t.Fatalf("模式化请求数=%d，期望 3", len(c.modes))
	}
	for _, m := range c.modes {
		if m != apiutil.ModeComment {
			t.Fatalf("mode=%+v", m)
		}
	}
}

func TestSocialFollowUnfollow(t *testing.T) {
	st := loginStore(t)
	c := &fakeSocialClient{byPath: map[string]string{
		"/v2/follow":   `{"status":1,"error_code":0,"data":{"is_friend":1}}`,
		"/v1/unfollow": `{"status":1,"error_code":0}`,
	}}
	svc := NewSocial(st, c)
	fc, err := svc.Follow(context.Background(), 88)
	if err != nil || !fc.Following || fc.Mutual == nil || !*fc.Mutual {
		t.Fatalf("Follow=%+v err=%v", fc, err)
	}
	dc, err := svc.Unfollow(context.Background(), 88)
	if err != nil || dc.Following {
		t.Fatalf("Unfollow=%+v err=%v", dc, err)
	}
}

func TestSocialArtistFollow(t *testing.T) {
	st := loginStore(t)
	c := &fakeSocialClient{byPath: map[string]string{
		"/followservice/v3/follow_singer":   `{"status":1}`,
		"/followservice/v3/unfollow_singer": `{"code":200}`,
	}}
	svc := NewSocial(st, c)
	if st1, err := svc.FollowArtist(context.Background(), 9); err != nil || !st1.Following {
		t.Fatalf("FollowArtist=%+v err=%v", st1, err)
	}
	if st2, err := svc.UnfollowArtist(context.Background(), 9); err != nil || st2.Following {
		t.Fatalf("UnfollowArtist=%+v err=%v", st2, err)
	}
}

func TestSocialBlacklist(t *testing.T) {
	st := loginStore(t)
	c := &fakeSocialClient{byPath: map[string]string{
		"/v2/get_list_items": `{"status":1,"error_code":0,"data":{"page":1,"pagesize":20,"total":0,"items":[]}}`,
	}}
	svc := NewSocial(st, c)
	if _, err := svc.Blacklist(context.Background(), BlacklistSong, 1, 20); err != nil {
		t.Fatalf("Blacklist: %v", err)
	}
	if _, err := svc.Blacklist(context.Background(), "bogus", 1, 20); err == nil {
		t.Fatal("非法标签应报错")
	}
	// AddBlacklist 复用 edit_list_items。
	c.byPath["/v1/edit_list_items"] = `{"status":1,"error_code":0}`
	ack, err := svc.AddBlacklist(context.Background(), BlacklistEntry{Label: BlacklistSinger, Key: "88", Name: "某歌手"})
	if err != nil || !ack.Updated {
		t.Fatalf("AddBlacklist=%+v err=%v", ack, err)
	}
}

func TestSocialSendMessageValidation(t *testing.T) {
	st := loginStore(t)
	c := &fakeSocialClient{byPath: map[string]string{
		"/v1/chat/send": `{"status":1,"errcode":0,"data":{"msgid":"m1"}}`,
	}}
	svc := NewSocial(st, c)
	if _, err := svc.SendMessage(context.Background(), 88, nil, "   ", "me"); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("空文本应 input: %v", err)
	}
	d, err := svc.SendMessage(context.Background(), 88, nil, "hi", "me")
	if err != nil || d.MsgID != "m1" {
		t.Fatalf("SendMessage=%+v err=%v", d, err)
	}
}

func TestSocialReadyGuards(t *testing.T) {
	if _, err := NewSocial(nil, &fakeSocialClient{}).Following(context.Background()); err == nil {
		t.Fatal("nil store 应报错")
	}
	if _, err := NewSocial(openStore(t), nil).Following(context.Background()); err == nil {
		t.Fatal("nil client 应报错")
	}
	_ = errors.New
}

func TestSocialCollectedVideos(t *testing.T) {
	st := loginStore(t)
	c := &fakeSocialClient{byPath: map[string]string{
		"/collectservice/v2/collect_list_mixvideo": `{"status":1,"error_code":0,"data":{"ctotal":"1","ver":"9","info":[{"video_id":"77","title":"MV一","singer_name":"歌手A","cover":"https://x/{size}.jpg","duration":180000}]}}`,
	}}
	svc := NewSocial(st, c)
	page, err := svc.CollectedVideos(context.Background(), 1, 30)
	if err != nil {
		t.Fatalf("CollectedVideos: %v", err)
	}
	if page == nil || len(page.Page.Items) != 1 {
		t.Fatalf("收藏视频页不符: %+v", page)
	}
}
