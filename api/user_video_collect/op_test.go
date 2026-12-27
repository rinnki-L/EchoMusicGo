package user_video_collect

import (
	"context"
	"encoding/json"
	"net/http"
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

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 9, Token: "tok", MID: "mid", DFID: "dfid"}
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0,"data":{"ctotal":"0","info":[]}}`)}
	if _, err := Execute(context.Background(), c, id, Query{Page: 2, PageSize: 30}); err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/collectservice/v2/collect_list_mixvideo" ||
		ep.Router != "" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Params["plat"] != "1" {
		t.Fatalf("params=%v", ep.Params)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["userid"] != float64(9) || body["token"] != "tok" || body["page"] != float64(2) || body["pagesize"] != float64(30) {
		t.Fatalf("body=%v", body)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{Page: 1, PageSize: 10}, apierr.KindAuthentication},
		{"token-only", apiutil.Identity{Token: "t"}, Query{Page: 1, PageSize: 10}, apierr.KindAuthentication},
		{"zero-page", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 0, PageSize: 10}, apierr.KindInput},
		{"size-zero", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 1, PageSize: 0}, apierr.KindInput},
		{"size-too-big", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 1, PageSize: 101}, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedClient{raw: []byte(`{"status":1,"error_code":0,"data":{"info":[]}}`)}
			_, err := Execute(context.Background(), c, tc.id, tc.q)
			if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != tc.kind {
				t.Fatalf("err=%v，期望 kind=%s", err, tc.kind)
			}
			if c.call != 0 {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}
