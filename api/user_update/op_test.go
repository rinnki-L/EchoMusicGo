package user_update

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedModeClient struct {
	ep    apiutil.Endpoint
	mode  apiutil.RequestMode
	raw   []byte
	err   error
	calls int
}

func (c *recordedModeClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.calls++
	c.ep, c.mode = ep, mode
	return c.raw, c.err
}

func strPtr(v string) *string { return &v }

func TestExecuteAssembly(t *testing.T) {
	old := nowSeconds
	nowSeconds = func() uint64 { return 1700000000 }
	defer func() { nowSeconds = old }()

	id := apiutil.Identity{MID: "mid-1", DFID: "dfid-1", UserID: 900001, Token: "fixture-token"}
	c := &recordedModeClient{raw: []byte(`{"status":1,"error_code":0,"data":""}`)}
	ack, apiErr := Execute(context.Background(), c, id, Query{
		Nickname:  strPtr("新昵称"),
		Gender:    func() *uint32 { v := uint32(1); return &v }(),
		Birthday:  strPtr(""),
		Signature: strPtr("签名"),
		Province:  strPtr("广东"),
		City:      strPtr("深圳"),
	})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if !ack.Updated {
		t.Fatal("成功应作 ack")
	}
	if c.mode != requestGrade {
		t.Fatalf("传输模式应为 request_grade: %+v", c.mode)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/update_userinfo" ||
		ep.Router != "update.user.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if len(ep.Params) != 0 {
		t.Fatalf("request_grade 清空默认参数，endpoint params 也应空: %v", ep.Params)
	}

	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 9 {
		t.Fatalf("body 键数不符: %v", body)
	}
	if body["clienttime"] != float64(1700000000) || body["appid"] != float64(3116) ||
		body["clientver"] != float64(11440) || body["mid"] != "mid-1" ||
		body["uuid"] != "-" || body["userid"] != float64(900001) {
		t.Fatalf("body 明文部分不符: %v", body)
	}
	if body["key"] != apiutil.TimestampKey(1700000000) {
		t.Fatalf("key 应为 timestamp_key: %v", body["key"])
	}
	p, _ := body["p"].(string)
	if len(p) != 256 || strings.ToUpper(p) != p {
		t.Fatalf("p 应为 128 字节大写 hex: len=%d", len(p))
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("data 应为对象: %v", body["data"])
	}
	want := map[string]any{
		"sex": "1", "nickname": "新昵称", "birthday": "", "signature": "签名",
		"province": "广东", "city": "深圳",
	}
	if len(data) != len(want) {
		t.Fatalf("data=%v", data)
	}
	for key, value := range want {
		if data[key] != value {
			t.Errorf("data[%s]=%v, want %v", key, data[key], value)
		}
	}
	// 明文 token 不得出现在请求体里。
	if strings.Contains(string(ep.Body), "fixture-token") {
		t.Fatal("请求体不应包含明文 token")
	}
}

func TestFieldsValidation(t *testing.T) {
	gender := func(v uint32) *uint32 { return &v }
	longSignature := strings.Repeat("a", 121)
	emoji120 := strings.Repeat("😀", 60) // 每个 emoji 2 个 UTF-16 码元
	emoji121 := strings.Repeat("😀", 61)

	cases := []struct {
		name  string
		query Query
		kind  string
		msg   string
	}{
		{"empty", Query{}, apierr.KindInput, "资料没有变化"},
		{"gender-invalid", Query{Gender: gender(3)}, apierr.KindInput, "性别无效"},
		{"gender-wins-over-empty-nickname", Query{Gender: gender(3), Nickname: strPtr("")}, apierr.KindInput, "性别无效"},
		{"nickname-empty", Query{Nickname: strPtr("")}, apierr.KindInput, "资料字段不能为空"},
		{"province-empty", Query{Province: strPtr("")}, apierr.KindInput, "资料字段不能为空"},
		{"city-empty", Query{City: strPtr("")}, apierr.KindInput, "资料字段不能为空"},
		{"signature-too-long", Query{Signature: strPtr(longSignature)}, apierr.KindInput, "个性签名最多120个字符"},
		{"signature-utf16-too-long", Query{Signature: strPtr(emoji121)}, apierr.KindInput, "个性签名最多120个字符"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, apiErr := fields(tc.query)
			if apiErr == nil || apiErr.Kind != tc.kind || apiErr.Message != tc.msg {
				t.Fatalf("fields(%+v) = %v", tc.query, apiErr)
			}
		})
	}

	// 生日/签名为空串是显式清空，不是「字段不能为空」。
	got, apiErr := fields(Query{Birthday: strPtr(""), Signature: strPtr("")})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got) != 2 || got["birthday"] != "" || got["signature"] != "" {
		t.Fatalf("清空语义不符: %v", got)
	}
	// 120 个 UTF-16 码元是上限，允许。
	if _, apiErr := fields(Query{Signature: strPtr(emoji120)}); apiErr != nil {
		t.Fatalf("120 码元应允许: %v", apiErr)
	}
	// 字段名按上游 wire 映射：gender → sex。
	sex, apiErr := fields(Query{Gender: gender(2)})
	if apiErr != nil || sex["sex"] != "2" {
		t.Fatalf("gender 应映射为 sex: %v %v", sex, apiErr)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	c := &recordedModeClient{raw: []byte(`{"status":1,"error_code":0}`)}
	id := apiutil.Identity{MID: "m", DFID: "d", UserID: 1, Token: "t"}
	for _, tc := range []struct {
		name  string
		id    apiutil.Identity
		query Query
		kind  string
	}{
		{"anonymous", apiutil.Identity{MID: "m", DFID: "d"}, Query{Nickname: strPtr("x")}, apierr.KindAuthentication},
		{"empty-patch", id, Query{}, apierr.KindInput},
		{"bad-gender", id, Query{Gender: func() *uint32 { v := uint32(9); return &v }()}, apierr.KindInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, apiErr := Execute(context.Background(), c, tc.id, tc.query)
			if apiErr == nil || apiErr.Kind != tc.kind {
				t.Fatalf("应 %s: %v", tc.kind, apiErr)
			}
			if c.calls != 0 {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}

func TestExecuteErrorTextHasNoCredentials(t *testing.T) {
	id := apiutil.Identity{MID: "m", DFID: "d", UserID: 1, Token: "fixture-token"}
	c := &recordedModeClient{err: apierr.New(apierr.KindTransport, "网络请求失败")}
	_, apiErr := Execute(context.Background(), c, id, Query{Nickname: strPtr("x")})
	if apiErr == nil {
		t.Fatal("期望错误")
	}
	if strings.Contains(apiErr.Error(), "fixture-token") || strings.Contains(apiErr.Error(), "http") {
		t.Fatalf("错误文本不应含凭证/URL: %q", apiErr.Error())
	}
}
