package user_verify

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apiutil"
	"probe/apierr"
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
	b, _ := json.Marshal(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"auth": "fixture-only", "valid": 1},
	})
	return b
}

func TestExecuteEndpointAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw(t)}
	got, err := Execute(context.Background(), c, id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Valid || got.Authorization != "fixture-only" {
		t.Fatalf("DTO 不符: %+v", got)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/user_verify" ||
		ep.Method != http.MethodGet {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Router != trackerRouter {
		t.Fatalf("Router=%q want %q", ep.Router, trackerRouter)
	}
	if ep.Params["module_id"] != "51" {
		t.Fatalf("Params=%+v", ep.Params)
	}
}

func TestErrorTextNoSecrets(t *testing.T) {
	// 错误文本不含 token/URL。
	err := apierr.New(apierr.KindAuthentication, "播放授权无效")
	if strings.Contains(err.Error(), "token") || strings.Contains(err.Error(), "http") {
		t.Fatalf("错误文本泄露凭证: %s", err.Error())
	}
}
