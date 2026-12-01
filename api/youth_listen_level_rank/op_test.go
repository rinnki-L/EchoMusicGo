package youth_listen_level_rank

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apiutil"
)

type recordingClient struct {
	called int
	ep     apiutil.Endpoint
	mode   apiutil.RequestMode
	raw    []byte
}

func (c *recordingClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.called++
	c.ep, c.mode = ep, mode
	return c.raw, nil
}

func TestExecuteEndpointAssembly(t *testing.T) {
	c := &recordingClient{raw: []byte(rankRaw)}
	id := apiutil.Identity{UserID: 42, Token: "secret-token", MID: "m", DFID: "d", UUID: "u"}
	if _, err := Execute(context.Background(), c, id, Query{RankType: 2, Page: 1, PageSize: 30}, 1700000000123); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if c.called != 1 || !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("应走 request_h5（cloud+clear_defaults）: %+v", c.mode)
	}
	if c.ep.Origin != apiutil.OriginConceptUserInfo || c.ep.Path != "/v1/youth/get_rank_list" ||
		c.ep.Router != "userinfoservice.kugou.com" || c.ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", c.ep)
	}
	params := map[string]string{}
	for k, v := range c.ep.Params {
		params[k] = v
	}
	want := map[string]string{
		"appid": "3116", "clientver": "11621", "clienttime": "1700000000123",
		"srcappid": "2919", "userid": "42", "token": id.Token, "mid": "m", "uuid": "-", "dfid": "d",
	}
	for k, v := range want {
		if params[k] != v {
			t.Fatalf("query %s=%q，期望 %q", k, params[k], v)
		}
	}
	sig := params["signature"]
	delete(params, "signature")
	if sig != apiutil.SignatureWeb(params, c.ep.Body) {
		t.Fatal("signature 应等于 apiutil.SignatureWeb(除签名外参数, body)")
	}
	var b struct {
		Userid string `json:"userid"`
		P      string `json:"p"`
		Params string `json:"params"`
	}
	if err := json.Unmarshal(c.ep.Body, &b); err != nil {
		t.Fatalf("body: %v", err)
	}
	if b.Userid != "42" || b.P == "" || b.Params == "" {
		t.Fatalf("body 不符: %+v", b)
	}
	if c.ep.Headers["User-Agent"] != "Android16-1070-11621-130-0-mobileCallProtocol-wifi" ||
		c.ep.Headers["KG-THash"] != "26c94b9" || c.ep.Headers["KG-FAKE"] != "42" ||
		c.ep.Headers["KG-CLIENTTIMEMS"] != "1700000000123" {
		t.Fatalf("头不符: %+v", c.ep.Headers)
	}
}

func TestExecuteValidation(t *testing.T) {
	id := apiutil.Identity{UserID: 42, Token: "secret-token-value", MID: "m", DFID: "d"}
	cases := []struct {
		name  string
		id    apiutil.Identity
		query Query
	}{
		{"anonymous", apiutil.Identity{}, Query{RankType: 2, Page: 1, PageSize: 30}},
		{"rank too low", id, Query{RankType: 1, Page: 1, PageSize: 30}},
		{"rank too high", id, Query{RankType: 5, Page: 1, PageSize: 30}},
		{"page zero", id, Query{RankType: 2, Page: 0, PageSize: 30}},
		{"size zero", id, Query{RankType: 2, Page: 1, PageSize: 0}},
		{"size too big", id, Query{RankType: 2, Page: 1, PageSize: 101}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordingClient{raw: []byte(rankRaw)}
			_, err := Execute(context.Background(), c, tc.id, tc.query, 1)
			if err == nil || c.called != 0 {
				t.Fatal("应报错且不发请求")
			}
			if strings.Contains(err.Error(), "http") || (tc.id.Token != "" && strings.Contains(err.Error(), tc.id.Token)) {
				t.Fatal("错误文本泄露 URL 或凭证")
			}
		})
	}
}
