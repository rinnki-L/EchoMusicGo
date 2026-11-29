package get_verify_info

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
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
	b, _ := json.Marshal(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"v_type": 32},
	})
	return b
}

func TestExecuteEndpointAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 123, Token: "t", MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw(t)}
	got, err := Execute(context.Background(), c, id, Query{EventID: "event-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "sms" {
		t.Fatalf("provider=%q", got.Provider)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/verifyservice/v3/get_verify_info" ||
		ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.EventID != "event-1" || body.UserID != 123 || body.PlatID != 2 ||
		body.RType != 1 || body.Wasm != 1 || body.I != "" || body.Sid != "" || body.Edt != "" {
		t.Fatalf("Body 不符: %+v", body)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	for _, q := range []Query{{EventID: ""}, {EventID: "   "}, {EventID: strings.Repeat("x", 4097)}} {
		c := &recordedClient{raw: successRaw(t)}
		if _, err := Execute(context.Background(), c, id, q); err == nil {
			t.Fatalf("q=%+v 期望校验失败", q)
		}
		if c.ep.Path != "" {
			t.Fatal("校验失败不应发起请求")
		}
	}
}
