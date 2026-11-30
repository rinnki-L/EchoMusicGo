package playlist_tracks_del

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

func successRaw() []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"listid":6409645,"list_ver":11}}`)
}

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token"}
	c := &recordedClient{raw: successRaw()}
	got, err := Execute(context.Background(), c, id, Query{CloudListID: 6409645, FileIDs: []uint64{111, 222}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision == nil || *got.Revision != 11 {
		t.Fatalf("revision=%v", got.Revision)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v4/delete_songs" ||
		ep.Router != "cloudlist.service.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	// 上游 params 为空（playlist_tracks_del.rs:75）。
	if len(ep.Params) != 0 {
		t.Fatalf("params 应为空: %v", ep.Params)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.UserID != 900001 || body.Token != "fixture-token" || body.ListID != 6409645 ||
		body.ListVer != 0 || body.Type != 0 {
		t.Fatalf("body=%+v", body)
	}
	if len(body.Data) != 2 || body.Data[0].FileID != 111 || body.Data[1].FileID != 222 {
		t.Fatalf("data=%+v", body.Data)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	tooMany := make([]uint64, 301)
	for i := range tooMany {
		tooMany[i] = uint64(i + 1)
	}
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{CloudListID: 1, FileIDs: []uint64{1}}, apierr.KindAuthentication},
		{"zero-list", id, Query{FileIDs: []uint64{1}}, apierr.KindInput},
		{"no-files", id, Query{CloudListID: 1}, apierr.KindInput},
		{"too-many", id, Query{CloudListID: 1, FileIDs: tooMany}, apierr.KindInput},
		{"zero-file", id, Query{CloudListID: 1, FileIDs: []uint64{0}}, apierr.KindInput},
		{"duplicate", id, Query{CloudListID: 1, FileIDs: []uint64{1, 1}}, apierr.KindInput},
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
