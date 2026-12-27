package get_verify_info

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	called bool
	id     apiutil.Identity
	ep     apiutil.Endpoint
	raw    []byte
	err    error
}

func (c *fakeClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.called = true
	c.id = id
	c.ep = ep
	return c.raw, c.err
}

func TestExecuteAssembly(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":34173}`)}
	id := apiutil.Identity{UserID: 7, Token: "tok", T1: "t1", DFID: "dfid", DeviceName: "Pixel", MID: "mid"}
	_, err := Execute(context.Background(), c, id, Query{EventID: "event-1"})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("期望业务错误，实际 %v", err)
	}
	if c.ep.Origin != apiutil.OriginGateway || c.ep.Path != "/verifyservice/v3/get_verify_info" ||
		c.ep.Method != http.MethodPost || c.ep.Router != "" {
		t.Fatalf("endpoint 不符: %+v", c.ep)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["eventid"] != "event-1" || body["userid"] != float64(7) || body["platid"] != float64(2) ||
		body["rtype"] != float64(1) || body["wasm"] != float64(1) {
		t.Fatalf("body 不符: %+v", body)
	}
	for _, key := range []string{"i", "sid", "edt"} {
		if body[key] != "" {
			t.Errorf("%s 应为空串: %v", key, body[key])
		}
	}
}

func TestExecuteValidation(t *testing.T) {
	for _, event := range []string{"", "   ", strings.Repeat("e", 4097)} {
		c := &fakeClient{}
		_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{EventID: event})
		if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
			t.Fatalf("event len=%d 期望 input，实际 %v", len(event), err)
		}
		if c.called {
			t.Fatal("校验失败不应发请求")
		}
	}
}

func TestRegistration(t *testing.T) {
	entry, ok := api.Lookup(opGetVerifyInfo)
	if !ok || entry.SnakeName != "get_verify_info" || entry.Upstream != "module/get_verify_info.rs" {
		t.Fatalf("注册项不符: %+v", entry)
	}
}
