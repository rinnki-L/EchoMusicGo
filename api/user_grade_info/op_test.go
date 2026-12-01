package user_grade_info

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

const gradeRaw = `{"status":1,"error_code":0,"data":{"userid":42,"p_grade":15,"p_speed":2.0,"d_sec":3600,"p_current_point":100,"p_grade_point":80,"p_next_grade_point":120,"p_next_grade":16}}`

func TestExecuteEndpointAssembly(t *testing.T) {
	c := &recordingClient{raw: []byte(gradeRaw)}
	id := apiutil.Identity{UserID: 42, Token: "secret-token", MID: "m", DFID: "d", UUID: "u"}
	got, err := Execute(context.Background(), c, id, Query{}, 1700000000)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got.Grade == nil || *got.Grade != 15 || got.ListeningSpeed == nil || *got.ListeningSpeed != 2 {
		t.Fatalf("DTO 不符: %+v", got)
	}
	if c.called != 1 || !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("应走 request_grade（cloud+clear_defaults）: %+v", c.mode)
	}
	if c.ep.Origin != apiutil.OriginGateway || c.ep.Path != "/v2/get_grade_info" ||
		c.ep.Router != "userinfo.user.kugou.com" || c.ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", c.ep)
	}
	if c.ep.Params["dfid"] != id.DFID || len(c.ep.Params) != 1 {
		t.Fatalf("query 只应带 dfid: %+v", c.ep.Params)
	}
	if c.ep.Headers["User-Agent"] != "Android15-1070-10597-201-0-get_user_grade_info-wifi" ||
		c.ep.Headers["Content-Type"] != "text/plain; charset=ISO-8859-1" || c.ep.Headers["KG-Rec"] != "1" {
		t.Fatalf("头不符: %+v", c.ep.Headers)
	}
	if len(c.ep.Headers["KG-THash"]) != 7 {
		t.Fatalf("KG-THash 应为 7 位: %q", c.ep.Headers["KG-THash"])
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["appid"] != "3116" || body["clientver"] != "10597" || body["type"] != float64(1) ||
		body["userid"] != float64(42) || body["clienttime"] != float64(1700000000) {
		t.Fatalf("body 固定字段不符: %+v", body)
	}
	if body["key"] != apiutil.GradeKey(1700000000) {
		t.Fatal("key 应复用 apiutil.GradeKey（落库盐，不展开）")
	}
	if p, _ := body["p"].(string); p == "" {
		t.Fatal("p 不应为空")
	}
	if _, ok := body["d_sec"]; ok {
		t.Fatal("查询请求不应带 d_sec")
	}
	if strings.Contains(errToString(err), "http") || strings.Contains(errToString(err), id.Token) {
		t.Fatal("错误文本泄露 URL 或凭证")
	}
}

func TestExecuteUsesOverrideUserID(t *testing.T) {
	c := &recordingClient{raw: []byte(gradeRaw)}
	other := uint64(99)
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}, Query{UserID: &other}, 1); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	var body map[string]any
	_ = json.Unmarshal(c.ep.Body, &body)
	if body["userid"] != float64(99) {
		t.Fatalf("未使用指定 user_id: %+v", body)
	}
}

func TestExecuteRejectsZeroUserID(t *testing.T) {
	c := &recordingClient{raw: []byte(gradeRaw)}
	_, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{}, 1)
	if err == nil || c.called != 0 {
		t.Fatal("user_id=0 应报错且不发请求")
	}
}

func errToString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
