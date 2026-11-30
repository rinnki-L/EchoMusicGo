package playlist_update

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
)

type recordedCloudClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *recordedCloudClient) RequestCloud(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

// withSeams 固定测试缝：seed=A1b2C3、时间 1700000000。
func withSeams(t *testing.T) (string, func()) {
	t.Helper()
	const seed = "A1b2C3"
	old := encrypted
	encrypted = func(ctx context.Context, client cloudlist.Client, id apiutil.Identity, path string, body any) ([]byte, *apierr.ApiError) {
		return cloudlist.EncryptedAt(ctx, client, id, path, body, 1700000000, seed)
	}
	return seed, func() { encrypted = old }
}

func TestExecuteAssembly(t *testing.T) {
	seed, restore := withSeams(t)
	defer restore()

	id := apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "m", DFID: "d"}
	reply, err := apiutil.PlaylistEnvelopeWithSeed(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"userid": 900001, "info": map[string]any{"listid": 6409645, "pic": "http://img/{size}/c.jpg"}},
	}, id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	title := "新标题"
	cover := "custom/abcdef.png"
	c := &recordedCloudClient{raw: reply.Body}
	got, err := Execute(context.Background(), c, id, Query{
		CloudListID:    6409645,
		Kind:           KindCollected,
		TotalRevision:  979,
		SortIndex:      -3,
		Title:          &title,
		Description:    "简介",
		Tags:           "tag1,tag2",
		CoverReference: &cover,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.CoverURL == nil || *got.CoverURL != "http://img/240/c.jpg" {
		t.Fatalf("cover_url=%v", got.CoverURL)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/modify_list" ||
		ep.Router != "cloudlist.service.kugou.com" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Params["clienttime"] != "1700000000" || ep.Params["key"] != "bad0ee207bf429bd91402b77fc8f7a5b" {
		t.Fatalf("Params 不符: %v", ep.Params)
	}
	if p := ep.Params["p"]; p != strings.ToUpper(p) || len(p) != 256 {
		t.Fatalf("p 应为大写 256 hex: %q", p)
	}

	checker, err := apiutil.PlaylistEnvelopeWithSeed(buildBody(Query{
		CloudListID:    6409645,
		TotalRevision:  979,
		SortIndex:      -3,
		Title:          &title,
		Description:    "简介",
		Tags:           "tag1,tag2",
		CoverReference: &cover,
	}, 1), id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := checker.Decrypt(ep.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(plain, &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"listid": float64(6409645), "total_ver": float64(979), "type": float64(1),
		"sort": float64(-3), "intro": "简介", "tags": "tag1,tag2",
		"name": "新标题", "pic": "custom/abcdef.png",
	}
	if len(body) != len(want) {
		t.Fatalf("body=%v", body)
	}
	for k, v := range want {
		if body[k] != v {
			t.Fatalf("body[%q]=%v want %v", k, body[k], v)
		}
	}
}

func TestExecuteOmitsOptionalFields(t *testing.T) {
	seed, restore := withSeams(t)
	defer restore()

	id := apiutil.Identity{UserID: 1, Token: "t"}
	reply, err := apiutil.PlaylistEnvelopeWithSeed(map[string]any{"status": 1, "error_code": 0, "data": nil}, 1, "t", seed)
	if err != nil {
		t.Fatal(err)
	}
	c := &recordedCloudClient{raw: reply.Body}
	// Kind 零值按 owned；无 title/cover 时 body 不含 name/pic。
	if _, err := Execute(context.Background(), c, id, Query{CloudListID: 5, TotalRevision: 1}); err != nil {
		t.Fatal(err)
	}
	checker, err := apiutil.PlaylistEnvelopeWithSeed(buildBody(Query{CloudListID: 5, TotalRevision: 1}, 0), 1, "t", seed)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := checker.Decrypt(c.ep.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(plain, &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["name"]; ok {
		t.Fatalf("无 title 不应写 name: %v", body)
	}
	if _, ok := body["pic"]; ok {
		t.Fatalf("无 cover 不应写 pic: %v", body)
	}
	if body["type"] != float64(0) {
		t.Fatalf("零值 Kind 应为 owned(0): %v", body["type"])
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	validTitle := "标题"
	longDesc := strings.Repeat("x", 16385)
	longTags := strings.Repeat("x", 4097)
	longTitle := strings.Repeat("x", 1025)
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{CloudListID: 1}, apierr.KindAuthentication},
		{"zero-id", apiutil.Identity{UserID: 1, Token: "t"}, Query{}, apierr.KindInput},
		{"long-desc", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, Description: longDesc}, apierr.KindInput},
		{"long-tags", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, Tags: longTags}, apierr.KindInput},
		{"empty-title", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, Title: strPtr(" ")}, apierr.KindInput},
		{"long-title", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, Title: &longTitle}, apierr.KindInput},
		{"cover-no-prefix", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, CoverReference: strPtr("abcdef.png")}, apierr.KindInput},
		{"cover-empty-base", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, CoverReference: strPtr("custom/.png")}, apierr.KindInput},
		{"cover-dot", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, CoverReference: strPtr("custom/a.png.png")}, apierr.KindInput},
		{"cover-space", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, CoverReference: strPtr("custom/a b.png")}, apierr.KindInput},
		{"cover-wrong-ext", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, CoverReference: strPtr("custom/a.jpg")}, apierr.KindInput},
		{"bad-kind", apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1, Kind: Kind("weird"), Title: &validTitle}, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedCloudClient{}
			_, err := Execute(context.Background(), c, tc.id, tc.q)
			if err == nil {
				t.Fatal("期望校验失败")
			}
			if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != tc.kind {
				t.Fatalf("kind 不符: %v", err)
			}
			if c.call != 0 {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}

func TestValidFileName(t *testing.T) {
	ok := []string{"a.png", "ABC-1_2.png", strings.Repeat("a", 251) + ".png"}
	for _, name := range ok {
		if !validFileName(name) {
			t.Fatalf("%q 应有效", name)
		}
	}
	bad := []string{"", ".png", "a.PNG", "a.jpg", strings.Repeat("a", 252) + ".png", "a/b.png"}
	for _, name := range bad {
		if validFileName(name) {
			t.Fatalf("%q 应无效", name)
		}
	}
}

func strPtr(s string) *string { return &s }
