package user_history

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func successRaw() []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"userid":"900001","has_more":0,"songs":[]}}`)
}

func TestExecuteAssemblyWithoutCursor(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token"}
	c := &recordedClient{raw: successRaw()}
	page, err := Execute(context.Background(), c, id, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.HasMore == nil || *page.HasMore {
		t.Fatalf("has_more=%v", page.HasMore)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/playhistory/v1/get_songs" ||
		ep.Method != http.MethodPost || ep.Router != "" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	// 普通请求 params 为空（user_history.rs:187）。
	if len(ep.Params) != 0 {
		t.Fatalf("params 应为空: %v", ep.Params)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["token"] != "fixture-token" || body["userid"] != float64(900001) ||
		body["source_classify"] != "app" || body["to_subdivide_sr"] != float64(1) {
		t.Fatalf("body=%v", body)
	}
	if _, ok := body["bp"]; ok {
		t.Fatalf("无游标不应写 bp: %v", body)
	}
}

func TestExecuteAssemblyWithCursor(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	bp := ""
	c := &recordedClient{raw: successRaw()}
	if _, err := Execute(context.Background(), c, id, Query{BP: &bp}); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	// Some("") 也要写出（上游 if let Some(bp)）。
	value, ok := body["bp"]
	if !ok || value != "" {
		t.Fatalf("bp 应存在且为空串: %v", body)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	longBP := strings.Repeat("x", maxCursorBytes+1)
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{}, apierr.KindAuthentication},
		{"token-only", apiutil.Identity{Token: "t"}, Query{}, apierr.KindAuthentication},
		{"long-cursor", apiutil.Identity{UserID: 1, Token: "t"}, Query{BP: &longBP}, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedClient{raw: successRaw()}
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
