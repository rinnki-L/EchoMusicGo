package playlist_sort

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
		"data": map[string]any{"listid": 6409645, "info": []any{map[string]any{"listid": 6409645, "type": 0, "sort": 0}}},
	}, id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	q := Query{
		TotalRevision: 979,
		Positions: []Position{
			{CloudListID: 6409645, Kind: KindOwned, Position: 0},
			{CloudListID: 111, Kind: KindCollected, Position: 1},
		},
	}
	c := &recordedCloudClient{raw: reply.Body}
	got, err := Execute(context.Background(), c, id, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Positions) != 1 {
		t.Fatalf("positions=%+v", got.Positions)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/modify_list_sort" ||
		ep.Router != "cloudlist.service.kugou.com" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Params["clienttime"] != "1700000000" || ep.Params["key"] != cloudlist.KeyedTime(1700000000) {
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
		TotalVer uint64 `json:"total_ver"`
		Data     []struct {
			ListID uint64 `json:"listid"`
			Type   uint32 `json:"type"`
			Sort   uint32 `json:"sort"`
		} `json:"data"`
	}
	if err := json.Unmarshal(plain, &body); err != nil {
		t.Fatal(err)
	}
	if body.TotalVer != 979 || len(body.Data) != 2 {
		t.Fatalf("body=%+v", body)
	}
	if body.Data[0].ListID != 6409645 || body.Data[0].Type != 0 || body.Data[0].Sort != 0 ||
		body.Data[1].ListID != 111 || body.Data[1].Type != 1 || body.Data[1].Sort != 1 {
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
		{"anonymous", apiutil.Identity{}, Query{Positions: []Position{{CloudListID: 1}}}, apierr.KindAuthentication},
		{"empty", id, Query{}, apierr.KindInput},
		{"zero-list", id, Query{Positions: []Position{{CloudListID: 0}}}, apierr.KindInput},
		{"dup-list", id, Query{Positions: []Position{{CloudListID: 1, Kind: KindOwned, Position: 0}, {CloudListID: 1, Kind: KindCollected, Position: 1}}}, apierr.KindInput},
		{"dup-kind-pos", id, Query{Positions: []Position{{CloudListID: 1, Kind: KindOwned, Position: 0}, {CloudListID: 2, Kind: KindOwned, Position: 0}}}, apierr.KindInput},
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

func TestValidationAllowsSamePositionAcrossKinds(t *testing.T) {
	// (owned,0) 与 (collected,0) 是不同组合，允许。
	q := Query{Positions: []Position{
		{CloudListID: 1, Kind: KindOwned, Position: 0},
		{CloudListID: 2, Kind: KindCollected, Position: 0},
	}}
	if apiErr := validate(q); apiErr != nil {
		t.Fatalf("跨 kind 同 position 应通过: %v", apiErr)
	}
}
