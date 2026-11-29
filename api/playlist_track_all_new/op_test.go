package playlist_track_all_new

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"probe/apiutil"
)

type recordedClient struct {
	ep  apiutil.Endpoint
	id  apiutil.Identity
	raw []byte
	err error
}

func (c *recordedClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func successRaw(t *testing.T) []byte {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": map[string]any{"info": []any{}}})
	return b
}

func TestExecuteEndpointAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "t", MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw(t)}
	_, err := Execute(context.Background(), c, id, Query{CloudListID: 6409645, Page: 2, PageSize: 300})
	if err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v4/get_list_all_file_v3" ||
		ep.Method != http.MethodPost || ep.Router != cloudListHost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.ListID != 6409645 || body.UserID != 900001 || body.Type != 0 ||
		body.Page != 2 || body.PageSize != 300 || body.AreaCode != 1 ||
		body.AllPlatform != 1 || body.ShowCover != 1 || body.Token != "t" {
		t.Fatalf("Body 不符: %+v", body)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
	}{
		{"anonymous", apiutil.Identity{}, Query{CloudListID: 1, Page: 1, PageSize: 10}},
		{"zero-list", id, Query{CloudListID: 0, Page: 1, PageSize: 10}},
		{"zero-page", id, Query{CloudListID: 1, Page: 0, PageSize: 10}},
		{"size-too-large", id, Query{CloudListID: 1, Page: 1, PageSize: 301}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedClient{raw: successRaw(t)}
			if _, err := Execute(context.Background(), c, tc.id, tc.q); err == nil {
				t.Fatal("期望校验失败")
			}
			if c.ep.Path != "" {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}
