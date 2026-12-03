package user_video_collect

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	raw []byte
	ep  apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.ep = ep
	return f.raw, nil
}

// 防的回归：分页/登录校验被绕过（非法参数也发请求）。
func TestExecuteValidationNoRequest(t *testing.T) {
	c := &fakeClient{}
	cases := []struct {
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{apiutil.Identity{}, Query{Page: 1, PageSize: 20}, apierr.KindAuthentication},
		{apiutil.Identity{UserID: 9, Token: "t"}, Query{Page: 0, PageSize: 20}, apierr.KindInput},
		{apiutil.Identity{UserID: 9, Token: "t"}, Query{Page: 1, PageSize: 0}, apierr.KindInput},
		{apiutil.Identity{UserID: 9, Token: "t"}, Query{Page: 1, PageSize: 101}, apierr.KindInput},
	}
	for _, tc := range cases {
		if _, err := Execute(context.Background(), c, tc.id, tc.q); err == nil {
			t.Fatalf("id=%+v q=%+v 期望错误", tc.id, tc.q)
		} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != tc.kind {
			t.Fatalf("id=%+v q=%+v err=%v，期望 %s", tc.id, tc.q, err, tc.kind)
		}
	}
	if len(c.ep.Path) != 0 {
		t.Fatal("校验失败不应发请求")
	}
}

// 防的回归：收藏列表请求路径/分页参数写错，导致拿到别的列表或第 0 页。
func TestExecuteBuildsCollectListRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"ctotal":0,"info":[]}}`)}
	id := apiutil.Identity{UserID: 9, Token: "tok"}
	// query 的原始值会被 convert 用于分页 DTO，这里同时确认 body 用同一组值。
	page, err := Execute(context.Background(), c, id, Query{Page: 3, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if c.ep.Path != "/collectservice/v2/collect_list_mixvideo" || c.ep.Method != "POST" ||
		c.ep.Params["plat"] != "1" || c.ep.Origin != apiutil.OriginGateway {
		t.Fatalf("endpoint=%+v", c.ep)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["userid"] != float64(9) || body["token"] != "tok" || body["page"] != float64(3) || body["pagesize"] != float64(50) {
		t.Fatalf("body=%v", body)
	}
	if page.Page.Page == nil || *page.Page.Page != 3 || page.Page.PageSize == nil || *page.Page.PageSize != 50 {
		t.Fatalf("page=%+v", page.Page)
	}
}
