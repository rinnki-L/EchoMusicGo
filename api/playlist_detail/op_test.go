package playlist_detail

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
	b, _ := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": []any{}})
	return b
}

func TestExecuteEndpointAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 42, Token: "t", MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw(t)}
	_, err := Execute(context.Background(), c, id, Query{GlobalIDs: []string{"g1", "g2"}})
	if err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v3/get_list_info" ||
		ep.Method != http.MethodPost || ep.Router != pubSongsHost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 2 || body.Data[0].GlobalCollectionID != "g1" ||
		body.Data[1].GlobalCollectionID != "g2" || body.UserID != 42 || body.Token != "t" {
		t.Fatalf("Body 不符: %+v", body)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	cases := [][]string{
		nil,
		{},
		{""},
		{"a,b"},
		{string(make([]byte, 257))},
	}
	for _, ids := range cases {
		c := &recordedClient{raw: successRaw(t)}
		if _, err := Execute(context.Background(), c, id, Query{GlobalIDs: ids}); err == nil {
			t.Fatalf("ids=%v 期望校验失败", ids)
		}
		if c.ep.Path != "" {
			t.Fatal("校验失败不应发起请求")
		}
	}
	// >100 个 id。
	ids := make([]string, 101)
	for i := range ids {
		ids[i] = "g"
	}
	c := &recordedClient{raw: successRaw(t)}
	if _, err := Execute(context.Background(), c, id, Query{GlobalIDs: ids}); err == nil {
		t.Fatal(">100 ids 期望校验失败")
	}
}
