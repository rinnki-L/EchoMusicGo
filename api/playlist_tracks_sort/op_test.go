package playlist_tracks_sort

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

	id := apiutil.Identity{UserID: 900001, Token: "fixture-token"}
	reply, err := apiutil.PlaylistEnvelopeWithSeed(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"listid": 6409645, "info": []any{map[string]any{"fileid": 111, "sort": 0}}},
	}, id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	q := Query{
		CloudListID: 6409645,
		Revision:    979,
		Positions: []Position{
			{FileID: 111, Position: 0},
			{FileID: 222, Position: 1},
		},
	}
	c := &recordedCloudClient{raw: reply.Body}
	got, err := Execute(context.Background(), c, id, q)
	if err != nil {
		t.Fatal(err)
	}
	if got.Outcomes == nil || len(*got.Outcomes) != 1 {
		t.Fatalf("outcomes=%v", got.Outcomes)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/modify_song_sort" ||
		ep.Router != "cloudlist.service.kugou.com" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Params["clienttime"] != "1700000000" || ep.Params["key"] != "bad0ee207bf429bd91402b77fc8f7a5b" {
		t.Fatalf("Params 不符: %v", ep.Params)
	}
	if p := ep.Params["p"]; p != strings.ToUpper(p) || len(p) != 256 {
		t.Fatalf("p 应为大写 256 hex: %q", p)
	}

	checker, err := apiutil.PlaylistEnvelopeWithSeed(buildBody(q), id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := checker.Decrypt(ep.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		ListID  uint64 `json:"listid"`
		ListVer uint64 `json:"list_ver"`
		Type    uint32 `json:"type"`
		Data    []struct {
			FileID uint64 `json:"fileid"`
			Sort   uint32 `json:"sort"`
		} `json:"data"`
	}
	if err := json.Unmarshal(plain, &body); err != nil {
		t.Fatal(err)
	}
	if body.ListID != 6409645 || body.ListVer != 979 || body.Type != 0 {
		t.Fatalf("body=%+v", body)
	}
	if len(body.Data) != 2 || body.Data[0].FileID != 111 || body.Data[0].Sort != 0 ||
		body.Data[1].FileID != 222 || body.Data[1].Sort != 1 {
		t.Fatalf("data=%+v", body.Data)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{CloudListID: 1, Positions: []Position{{FileID: 1}}}, apierr.KindAuthentication},
		{"zero-list", id, Query{Positions: []Position{{FileID: 1}}}, apierr.KindInput},
		{"no-positions", id, Query{CloudListID: 1}, apierr.KindInput},
		{"zero-file", id, Query{CloudListID: 1, Positions: []Position{{FileID: 0}}}, apierr.KindInput},
		{"dup-file", id, Query{CloudListID: 1, Positions: []Position{{FileID: 1, Position: 0}, {FileID: 1, Position: 1}}}, apierr.KindInput},
		{"dup-position", id, Query{CloudListID: 1, Positions: []Position{{FileID: 1, Position: 0}, {FileID: 2, Position: 0}}}, apierr.KindInput},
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

func TestExecuteLargePositionListAllowed(t *testing.T) {
	// 列表可跨页：超过 300 条也不应被页面大小上限拒绝（playlist_tracks_sort.rs:75-76）。
	id := apiutil.Identity{UserID: 1, Token: "t"}
	positions := make([]Position, 0, 301)
	for i := 0; i < 301; i++ {
		positions = append(positions, Position{FileID: uint64(i + 1), Position: uint32(i)})
	}
	if apiErr := validate(Query{CloudListID: 1, Positions: positions}); apiErr != nil {
		t.Fatalf("大列表应通过校验: %v", apiErr)
	}
	_ = id
}
