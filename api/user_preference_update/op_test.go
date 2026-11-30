package user_preference_update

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
	mode apiutil.RequestMode
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpointMode(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.call++
	c.id, c.ep, c.mode = id, ep, mode
	return c.raw, c.err
}

func strPtr(s string) *string { return &s }

func TestFields(t *testing.T) {
	got, apiErr := fields(Query{
		RecommendationMode: strPtr("song"),
		Languages:          strPtr(""), // 显式空值也要保留
	})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got) != 2 || got["mode"] != "song" {
		t.Fatalf("fields=%v", got)
	}
	if value, ok := got["lang"]; !ok || value != "" {
		t.Fatalf("显式空值应保留: %v", got)
	}
	if _, apiErr := fields(Query{}); apiErr == nil || apiErr.Kind != apierr.KindInput ||
		apiErr.Message != "偏好没有变化" {
		t.Fatalf("空 patch 应 input: %v", apiErr)
	}
}

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "mid", DFID: "dfid", UUID: "uuid-1"}
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0,"data":""}`)}
	ack, err := Execute(context.Background(), c, id, Query{
		RecommendationMode: strPtr("song"),
		Languages:          strPtr(`{"1":0.5}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !ack.Updated {
		t.Fatal("应为成功确认")
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/userpreferservice/v1/update_user_conf" ||
		ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("mode=%+v", c.mode)
	}
	if ep.Headers["User-Agent"] != "Android15-1070-11440-201-0-update_user_conf-wifi" {
		t.Fatalf("User-Agent=%q", ep.Headers["User-Agent"])
	}
	unsigned := map[string]string{}
	for key, value := range ep.Params {
		if key != "signature" {
			unsigned[key] = value
		}
	}
	if want := apiutil.SignatureAndroid(unsigned, ep.Body); ep.Params["signature"] != want {
		t.Fatalf("signature=%q want %q", ep.Params["signature"], want)
	}

	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["plat"] != float64(1) || body["userid"] != float64(900001) {
		t.Fatalf("body=%v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("更新请求应带 data: %v", body)
	}
	if len(data) != 2 || data["mode"] != "song" || data["lang"] != `{"1":0.5}` {
		t.Fatalf("data=%v", data)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{Gender: strPtr("1")}, apierr.KindAuthentication},
		{"no-change", apiutil.Identity{UserID: 1, Token: "t"}, Query{}, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedClient{raw: []byte(`{"status":1,"error_code":0}`)}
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
