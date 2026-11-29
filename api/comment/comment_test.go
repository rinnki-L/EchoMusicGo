package comment

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

// mockClient 记录 Endpoint 与 identity，断言不同 mode 的 path/params。
type mockClient struct {
	gotEP apiutil.Endpoint
	gotID apiutil.Identity
	calls int
	raw   []byte
	err   error
}

func (m *mockClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.calls++
	m.gotID = id
	m.gotEP = ep
	return m.raw, m.err
}

const commentOK = `{
  "status": 1, "err_code": 0, "message": "ok",
  "childrenid": "RES1", "current_page": 2, "count": 72, "comments_num": 9, "maxPage": 5,
  "list": [{
    "id":"c1", "special_id":"CAT", "special_child_id":"RES1", "special_child_name":"Song",
    "song_show_text":"show", "code":"CODE", "tid":"TID", "pid":"PID", "ori_cmt_id":"ORI",
    "content":"hello", "pcontent":"parent", "puser_id":"PU", "user_id":"U1", "user_name":"Alice",
    "user_pic":"https://img/{size}/avatar.jpg", "addtime":"2026-01-01", "location":"CN",
    "album_audio_id":"32042818", "reply_num":3, "comments_num":4, "vip_type":1, "y_type":2,
    "svip_level":3, "is_reply":4, "is_publish":5,
    "like":{"count":10,"haslike":true,"hasoppose":false,"likenum":11,"opposenum":0},
    "vinfo9":{"star_v_status":1,"auth_info":"auth"},
    "udetail":{"pendant_url":"p"},
    "vipinfo":{"vip_type":6},
    "images":"", "replys":""
  }],
  "classify_list":[{"id":1,"label":"Hot","icon":"i","cnt":10}],
  "hot_word_list":[{"content":"word","count":20}],
  "star_cmts":{"list":[{"id":"s1","content":"singer","images":"","replys":""}]}
}`

// TestResourceCodes 对齐 comment.rs:16-22 的真实协议常量。
func TestResourceCodes(t *testing.T) {
	tests := []struct {
		r    Resource
		want string
	}{
		{ResourceMusic, ResourceCodeMusic},
		{ResourceAlbum, ResourceCodeAlbum},
		{ResourcePlaylist, ResourceCodePlaylist},
	}
	wantHex := []string{
		"fc4be23b4e972707f36b8a828a93ba8a",
		"94f1792ced1df89aa68a7939eaf2efca",
		"ca53b96fe5a1d9c22d71c8f522ef7c4f",
	}
	for i, tc := range tests {
		if tc.r.Code() != wantHex[i] || tc.want != wantHex[i] {
			t.Errorf("Resource(%d).Code()=%q，期望 %q", tc.r, tc.r.Code(), wantHex[i])
		}
	}
}

// TestFetchPaths 对齐 comment.rs:405-436 与 08 文档第三节表格：
// mode0/1/2/3 + resource 的路径与专属参数分派。
func TestFetchPaths(t *testing.T) {
	hotword := "keyword"
	thread := "THREAD"
	category := uint64(42)
	mix := uint64(32042818)
	code := "custom-code"

	tests := []struct {
		name       string
		resource   Resource
		mode       uint8
		q          Query
		wantPath   string
		wantMethod string
		wantParams map[string]string
	}{
		{
			name:     "music list mode0",
			resource: ResourceMusic, mode: 0,
			q:        Query{ID: "123", Page: 1, PageSize: 30},
			wantPath: "/mcomment/v1/cmtlist",
			wantParams: map[string]string{
				"need_show_image": "1", "pagesize": "30", "code": ResourceCodeMusic,
				"p": "1", "show_classify": "1", "show_hotword_list": "1",
				"mixsongid": "123", "extdata": "0", "ver": "6",
			},
		},
		{
			name:     "album list mode0",
			resource: ResourceAlbum, mode: 0,
			q:        Query{ID: "ALB", Page: 2, PageSize: 20},
			wantPath: "/m.comment.service/v1/cmtlist",
			wantParams: map[string]string{
				"need_show_image": "1", "pagesize": "20", "code": ResourceCodeAlbum,
				"p": "2", "show_classify": "1", "show_hotword_list": "1",
				"childrenid": "ALB",
			},
		},
		{
			name:     "playlist list mode0",
			resource: ResourcePlaylist, mode: 0,
			q:        Query{ID: "PL", Page: 1, PageSize: 30},
			wantPath: "/m.comment.service/v1/cmtlist",
			wantParams: map[string]string{
				"need_show_image": "1", "pagesize": "30", "code": ResourceCodePlaylist,
				"p": "1", "show_classify": "1", "show_hotword_list": "1",
				"childrenid": "PL", "content_type": "0", "tag": "5",
			},
		},
		{
			name:     "music classify mode1",
			resource: ResourceMusic, mode: 1,
			q:        Query{ID: "123", Page: 3, PageSize: 20, CategoryID: &category},
			wantPath: "/mcomment/v1/cmt_classify_list",
			wantParams: map[string]string{
				"need_show_image": "1", "pagesize": "20", "code": ResourceCodeMusic,
				"page": "3", "type_id": "42", "sort_method": "2",
				"mixsongid": "123", "extdata": "0",
			},
		},
		{
			name:     "music hotword mode2",
			resource: ResourceMusic, mode: 2,
			q:        Query{ID: "123", Page: 1, PageSize: 30, HotWord: &hotword},
			wantPath: "/mcomment/v1/get_hot_word",
			wantParams: map[string]string{
				"need_show_image": "1", "pagesize": "30", "code": ResourceCodeMusic,
				"p": "1", "hot_word": "keyword", "mixsongid": "123", "extdata": "0",
			},
		},
		{
			name:     "music floor mode3",
			resource: ResourceMusic, mode: 3,
			q:        Query{ID: "123", Page: 1, PageSize: 10, ThreadID: &thread, MixSongID: &mix, Code: code},
			wantPath: "/mcomment/v1/hot_replylist",
			wantParams: map[string]string{
				"need_show_image": "1", "pagesize": "10", "code": "custom-code",
				"p": "1", "show_classify": "1", "show_hotword_list": "1",
				"tid": "THREAD", "mixsongid": "32042818", "childrenid": "123",
			},
		},
		{
			name:     "album floor mode3",
			resource: ResourceAlbum, mode: 3,
			q:        Query{ID: "ALB", Page: 1, PageSize: 10, ThreadID: &thread},
			wantPath: "/m.comment.service/v1/hot_replylist",
			wantParams: map[string]string{
				"need_show_image": "1", "pagesize": "10", "code": ResourceCodeAlbum,
				"p": "1", "show_classify": "1", "show_hotword_list": "1",
				"tid": "THREAD", "childrenid": "ALB",
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := &mockClient{raw: []byte(commentOK)}
			got, err := Fetch(context.Background(), m, apiutil.Identity{MID: "mid", DFID: "dfid"}, tc.q, tc.resource, tc.mode)
			if err != nil {
				t.Fatalf("Fetch 意外错误: %v", err)
			}
			if m.calls != 1 {
				t.Fatalf("RequestEndpoint 调用 %d 次，期望 1", m.calls)
			}
			ep := m.gotEP
			if ep.Origin != apiutil.OriginGateway || ep.Method != "POST" {
				t.Errorf("Origin=%q Method=%q，期望 gateway/POST", ep.Origin, ep.Method)
			}
			if ep.Path != tc.wantPath {
				t.Errorf("Path=%q，期望 %q", ep.Path, tc.wantPath)
			}
			if !reflect.DeepEqual(ep.Params, tc.wantParams) {
				t.Errorf("Params=%v，期望 %v", ep.Params, tc.wantParams)
			}
			if got.ResourceID != "RES1" {
				t.Errorf("Page.ResourceID=%q", got.ResourceID)
			}
		})
	}
}

// TestFetchValidation 断言非法入参不发请求，错误为 apierr.KindInput。
func TestFetchValidation(t *testing.T) {
	for _, q := range []Query{
		{ID: "", Page: 1, PageSize: 30},
		{ID: "x", Page: 0, PageSize: 30},
		{ID: "x", Page: 1, PageSize: 0},
	} {
		m := &mockClient{raw: []byte(commentOK)}
		_, err := Fetch(context.Background(), m, apiutil.Identity{}, q, ResourceMusic, 0)
		if err == nil {
			t.Fatalf("Query=%+v 期望错误", q)
		}
		if m.calls != 0 {
			t.Errorf("非法入参仍发请求 %d 次", m.calls)
		}
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindInput {
			t.Errorf("错误 kind=%v，期望 input", err)
		}
	}
}

// TestFetchConvertFixedVector 对齐 comment.rs:328-343：固定响应→Page DTO，
// images/replys 空串→空集合（:474-500），singer_comments 独立保留。
func TestFetchConvertFixedVector(t *testing.T) {
	m := &mockClient{raw: []byte(commentOK)}
	page, err := Fetch(context.Background(), m, apiutil.Identity{}, Query{ID: "RES1", Page: 2, PageSize: 30}, ResourceMusic, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page == nil || *page.Page != 2 || page.Total == nil || *page.Total != 72 ||
		page.ReplyTotal == nil || *page.ReplyTotal != 9 || page.MaximumPage == nil || *page.MaximumPage != 5 {
		t.Errorf("Page 计数=%+v", page)
	}
	if page.ServiceCode == nil || *page.ServiceCode != 0 || page.Message != "ok" {
		t.Errorf("service_code/message=%+v", page)
	}
	if len(page.Comments) != 1 {
		t.Fatalf("comments=%d，期望 1", len(page.Comments))
	}
	c := page.Comments[0]
	if c.ID != "c1" || c.ResourceID != "RES1" || c.CategoryID != "CAT" || c.ResourceName != "Song" ||
		c.DisplayText != "show" || c.Code != "CODE" || c.ThreadID != "TID" || c.ParentID != "PID" ||
		c.OriginalID != "ORI" || c.Content != "hello" || c.ParentContent != "parent" ||
		c.ParentUserID != "PU" || c.UserID != "U1" || c.UserName != "Alice" ||
		c.CreatedAt != "2026-01-01" || c.Location != "CN" {
		t.Errorf("Comment 文本字段=%+v", c)
	}
	if c.AvatarURL != "https://img/240/avatar.jpg" {
		t.Errorf("avatar=%q", c.AvatarURL)
	}
	if c.MixSongID == nil || *c.MixSongID != 32042818 || c.ReplyCount == nil || *c.ReplyCount != 3 ||
		c.CommentsCount == nil || *c.CommentsCount != 4 || c.VipType == nil || *c.VipType != 1 ||
		c.YoungVipType == nil || *c.YoungVipType != 2 || c.SvipLevel == nil || *c.SvipLevel != 3 ||
		c.ReplyCode == nil || *c.ReplyCode != 4 || c.PublishedCode == nil || *c.PublishedCode != 5 {
		t.Errorf("Comment 数值字段=%+v", c)
	}
	if c.Likes.Count == nil || *c.Likes.Count != 10 || c.Likes.HasLike == nil || !*c.Likes.HasLike ||
		c.Likes.HasOppose == nil || *c.Likes.HasOppose || c.Likes.LikeNum == nil || *c.Likes.LikeNum != 11 {
		t.Errorf("likes=%+v", c.Likes)
	}
	if c.Identity.StarVStatus == nil || *c.Identity.StarVStatus != 1 || c.Identity.AuthInfo != "auth" ||
		c.Decoration.PendantURL != "p" || c.Membership.VipType == nil || *c.Membership.VipType != 6 {
		t.Errorf("identity/decoration/membership=%+v/%+v/%+v", c.Identity, c.Decoration, c.Membership)
	}
	// 空串 images/replys → 空集合（非 nil）
	if c.Images == nil || len(c.Images) != 0 || c.Previews == nil || len(c.Previews) != 0 {
		t.Errorf("空串应得空集合: images=%v previews=%v", c.Images, c.Previews)
	}
	if len(page.SingerComments) != 1 || page.SingerComments[0].ID != "s1" || page.SingerComments[0].Content != "singer" {
		t.Errorf("singer_comments=%+v", page.SingerComments)
	}
	if len(page.Categories) != 1 || page.Categories[0].Label != "Hot" || len(page.HotWords) != 1 || page.HotWords[0].Content != "word" {
		t.Errorf("categories/hot_words=%+v/%+v", page.Categories, page.HotWords)
	}
}

// TestFetchBusinessFailure 对齐 comment.rs:345-347：status!=1 → business(err_code)。
func TestFetchBusinessFailure(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":0,"err_code":123,"list":[]}`)}
	_, err := Fetch(context.Background(), m, apiutil.Identity{}, Query{ID: "x", Page: 1, PageSize: 10}, ResourceMusic, 0)
	if err == nil {
		t.Fatal("期望业务失败")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 123 {
		t.Errorf("错误=%v，期望 business(123)", err)
	}
}

// TestFetchErrorSafety：传输错误原样透传，helper 自己产生的错误文本不含凭证/URL。
func TestFetchErrorSafety(t *testing.T) {
	transportErr := errors.New("https://evil?signature=SECRET&token=TOKEN")
	m := &mockClient{err: transportErr}
	_, err := Fetch(context.Background(), m, apiutil.Identity{}, Query{ID: "x", Page: 1, PageSize: 10}, ResourceMusic, 0)
	if !errors.Is(err, transportErr) {
		t.Errorf("传输错误未原样透传: %v", err)
	}
	_, err = Fetch(context.Background(), &mockClient{}, apiutil.Identity{}, Query{ID: "", Page: 1, PageSize: 10}, ResourceMusic, 0)
	if err == nil {
		t.Fatal("期望入参错误")
	}
	text := err.Error()
	for _, secret := range []string{"token", "signature", "https://", "SECRET"} {
		if strings.Contains(strings.ToLower(text), strings.ToLower(secret)) {
			t.Errorf("错误文本泄露 %q: %s", secret, text)
		}
	}
}

// TestFetchCollections 对齐 comment.rs:474-500：images/replys 为真实数组时
// 逐条解码，null 与空串→空集合，未映射键进 extension。
func TestFetchCollections(t *testing.T) {
	raw := `{"status":1,"err_code":0,"list":[{
		"id":"c1","content":"top",
		"images":[{"url":"https://img/{size}/1.jpg","width":10,"height":20,"label":"L","extra_img":1}],
		"replys":[{"id":"r1","content":"reply","images":"","replys":null}],
		"custom_key":"keep-me"
	}]}`
	m := &mockClient{raw: []byte(raw)}
	page, err := Fetch(context.Background(), m, apiutil.Identity{}, Query{ID: "x", Page: 1, PageSize: 10}, ResourceMusic, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := page.Comments[0]
	if len(c.Images) != 1 || c.Images[0].URL != "https://img/{size}/1.jpg" ||
		c.Images[0].Width == nil || *c.Images[0].Width != 10 {
		t.Errorf("images=%+v", c.Images)
	}
	if len(c.Previews) != 1 || c.Previews[0].ID != "r1" || c.Previews[0].Content != "reply" {
		t.Errorf("previews=%+v", c.Previews)
	}
	// 嵌套 reply 的空串 images / null replys → 空集合
	if c.Previews[0].Images == nil || len(c.Previews[0].Images) != 0 ||
		c.Previews[0].Previews == nil || len(c.Previews[0].Previews) != 0 {
		t.Errorf("嵌套空集合失败: %+v", c.Previews[0])
	}
	// 未映射键进 extension（评论级 + 图片级）
	if _, ok := c.Extension["custom_key"]; !ok {
		t.Errorf("extension 未保留 custom_key: %+v", c.Extension)
	}
	if _, ok := c.Images[0].Extension["extra_img"]; !ok {
		t.Errorf("image extension 未保留 extra_img: %+v", c.Images[0].Extension)
	}
}

// TestFetchMode1RequiresCategory 对齐 comment.rs:412：mode1 缺 category_id
// 必须在发请求前报 input 错误。
func TestFetchMode1RequiresCategory(t *testing.T) {
	m := &mockClient{raw: []byte(commentOK)}
	_, err := Fetch(context.Background(), m, apiutil.Identity{}, Query{ID: "123", Page: 1, PageSize: 20}, ResourceMusic, 1)
	if err == nil {
		t.Fatal("mode1 缺 category_id 期望错误")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindInput {
		t.Errorf("错误 kind=%v，期望 input", err)
	}
	if m.calls != 0 {
		t.Errorf("缺 category_id 仍发请求 %d 次", m.calls)
	}
}
