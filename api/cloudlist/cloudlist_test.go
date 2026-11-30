package cloudlist

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

func TestAccount(t *testing.T) {
	cases := []struct {
		name string
		id   apiutil.Identity
		want bool
	}{
		{"anonymous", apiutil.Identity{}, false},
		{"token-only", apiutil.Identity{Token: "t"}, false},
		{"user-only", apiutil.Identity{UserID: 1}, false},
		{"ok", apiutil.Identity{UserID: 1, Token: "t"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Account(tc.id)
			if tc.want {
				if err != nil {
					t.Fatalf("期望通过: %v", err)
				}
				return
			}
			// 对齐 cloudlist.rs:13-19：固定文案「请先登录」，不含凭证。
			if err == nil || err.Kind != apierr.KindAuthentication || err.Message != "请先登录" {
				t.Fatalf("期望 authentication/请先登录: %v", err)
			}
		})
	}
}

func TestValidID(t *testing.T) {
	if err := ValidID(1); err != nil {
		t.Fatalf("合法 ID 被拒: %v", err)
	}
	for _, id := range []uint64{0, 1 << 63} {
		err := ValidID(id)
		if err == nil || err.Kind != apierr.KindInput || err.Message != "云歌单或文件 ID 无效" {
			t.Fatalf("id=%d 应 input: %v", id, err)
		}
	}
}

func TestText(t *testing.T) {
	cases := []struct {
		name       string
		value      string
		limit      int
		allowEmpty bool
		ok         bool
	}{
		{"normal", "歌单", 8, false, true},
		{"empty-rejected", "", 8, false, false},
		{"blank-rejected", "   ", 8, false, false},
		{"empty-allowed", "", 8, true, true},
		{"over-bytes", "abcd", 3, true, false},
		{"nul", "a\x00b", 8, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Text(tc.value, tc.limit, tc.allowEmpty)
			if tc.ok {
				if err != nil {
					t.Fatalf("期望通过: %v", err)
				}
				return
			}
			if err == nil || err.Kind != apierr.KindInput || err.Message != "歌单文本参数无效" {
				t.Fatalf("期望 input/歌单文本参数无效: %v", err)
			}
		})
	}
}

type wireData struct {
	UserID      *uint64 `json:"userid"`
	PreTotalVer *uint64 `json:"pre_total_ver"`
	Info        *struct {
		ListID *uint64 `json:"listid"`
	} `json:"info"`
}

func TestDecodeSuccessAndOptionSemantics(t *testing.T) {
	// 字符串数字与坏可选值：optional 语义下坏值不连坐整行。
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":"900001","pre_total_ver":"abc","info":{"listid":123}}}`)
	got, apiErr := Decode[wireData](raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID == nil || *got.UserID != 900001 {
		t.Fatalf("userid=%v", got.UserID)
	}
	if got.PreTotalVer != nil {
		t.Fatalf("坏可选值应为 nil: %v", *got.PreTotalVer)
	}
	if got.Info == nil || got.Info.ListID == nil || *got.Info.ListID != 123 {
		t.Fatalf("info=%+v", got.Info)
	}

	// data=null → 零值（Option<Data> 的 None → default）。
	got, apiErr = Decode[wireData]([]byte(`{"status":1,"error_code":0,"data":null}`))
	if apiErr != nil || got.Info != nil || got.UserID != nil {
		t.Fatalf("data=null 应零值: %+v err=%v", got, apiErr)
	}
}

func TestDecodeErrors(t *testing.T) {
	// 20017 → authentication（cloudlist.rs:45-47）。
	if _, err := Decode[wireData]([]byte(`{"status":0,"error_code":20017}`)); err == nil ||
		err.Kind != apierr.KindAuthentication || err.Code == nil || *err.Code != 20017 {
		t.Fatalf("20017 应 authentication: %v", err)
	}
	// 业务失败码保留。
	if _, err := Decode[wireData]([]byte(`{"status":0,"error_code":30001}`)); err == nil ||
		err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != 30001 {
		t.Fatalf("30001 应 business: %v", err)
	}
	// 信封缺 error_code / status 非数值 → decode。
	for _, raw := range []string{`{"status":1}`, `{"status":"x","error_code":0}`, `not json`} {
		if _, err := Decode[wireData]([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", raw, err)
		}
	}
	// 根节点形状严格：data 是字符串 → decode（对齐上游 from_value 严格）。
	if _, err := Decode[wireData]([]byte(`{"status":1,"error_code":0,"data":"invalid"}`)); err == nil ||
		err.Kind != apierr.KindDecode {
		t.Fatalf("data 非对象应 decode: %v", err)
	}
}

// TestKeyedTimeFixedVector 用上游固定向量钉住 md5(secret+time)：
// crates/echo-api/src/util/crypto.rs:459-462（keyed_time(1700000000)）。
func TestKeyedTimeFixedVector(t *testing.T) {
	if got := KeyedTime(1700000000); got != "bad0ee207bf429bd91402b77fc8f7a5b" {
		t.Fatalf("KeyedTime=%s", got)
	}
}

func TestWriteParams(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token"}
	params := WriteParams(id)
	if params["last_area"] != "gztx" || params["userid"] != "900001" || params["token"] != "fixture-token" {
		t.Fatalf("params=%v", params)
	}
	if params["last_time"] == "" || strings.Trim(params["last_time"], "0123456789") != "" {
		t.Fatalf("last_time 应为秒级数字: %q", params["last_time"])
	}
}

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

// TestEncryptedFixedVector 用上游固定向量（crypto.rs:428-466）验证：
// seed=A1b2C3 / userid=123 / token=fixture-token / {"listid":123,"type":0}
// 的密文、p 大写、keyed_time 与请求装配。
func TestEncryptedFixedVector(t *testing.T) {
	const seed = "A1b2C3"
	id := apiutil.Identity{UserID: 123, Token: "fixture-token"}
	body := map[string]any{"listid": 123, "type": 0}

	reply, err := apiutil.PlaylistEnvelopeWithSeed(map[string]any{"status": 1, "error_code": 0, "data": nil}, id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	client := &recordedCloudClient{raw: reply.Body}
	plain, apiErr := EncryptedAt(context.Background(), client, id, "/v1/modify_list", body, 1700000000, seed)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if string(plain) != `{"data":null,"error_code":0,"status":1}` {
		t.Fatalf("响应未按 seed 解密: %s", plain)
	}

	ep := client.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/modify_list" ||
		ep.Router != "cloudlist.service.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Params["clienttime"] != "1700000000" || ep.Params["key"] != "bad0ee207bf429bd91402b77fc8f7a5b" {
		t.Fatalf("Params 不符: %v", ep.Params)
	}
	if _, ok := ep.Params["token"]; ok {
		t.Fatal("云传输 query 不应带 token")
	}
	if _, ok := ep.Params["userid"]; ok {
		t.Fatal("云传输 query 不应带 userid")
	}
	p := ep.Params["p"]
	if p != strings.ToUpper(p) || len(p) != 256 {
		t.Fatalf("p 应为大写 256 hex: len=%d", len(p))
	}
	if _, err := hex.DecodeString(p); err != nil {
		t.Fatalf("p 不是 hex: %v", err)
	}
	// 固定向量：密文与上游 crypto.rs:433-446 完全一致。
	if got := hex.EncodeToString(ep.Body); got != "93a42d45891d448c849f3ab521eae7c6b837287d88d8bbe2426c07329c0278fb" {
		t.Fatalf("body 密文=%s", got)
	}
	checker, err := apiutil.PlaylistEnvelopeWithSeed(body, id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	decrypted, err := checker.Decrypt(ep.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(decrypted) != `{"listid":123,"type":0}` {
		t.Fatalf("请求 body 解密=%s", decrypted)
	}
	for _, key := range []string{"Content-Type", "kg-rc", "kg-thash", "kg-rec", "kg-rf"} {
		if ep.Headers[key] == "" {
			t.Fatalf("缺 header %s: %v", key, ep.Headers)
		}
	}
	if ep.Headers["Content-Type"] != "application/json;charset=utf-8" {
		t.Fatalf("Content-Type=%q", ep.Headers["Content-Type"])
	}
}

func TestEncryptedRequiresAccountBeforeRequest(t *testing.T) {
	client := &recordedCloudClient{}
	_, apiErr := EncryptedAt(context.Background(), client, apiutil.Identity{}, "/v1/modify_list", map[string]any{}, 1, "")
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("匿名应 authentication: %v", apiErr)
	}
	if client.call != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}

func TestEncryptedDecryptFailureIsDecode(t *testing.T) {
	id := apiutil.Identity{UserID: 123, Token: "t"}
	// 非密文响应（长度不是块大小整数倍）→ decode，且错误不含响应内容。
	client := &recordedCloudClient{raw: []byte(`{"status":0}`)}
	_, apiErr := EncryptedAt(context.Background(), client, id, "/v1/modify_list", map[string]any{}, 1, "A1b2C3")
	if apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("应 decode: %v", apiErr)
	}
	if strings.Contains(apiErr.Error(), "status") || strings.Contains(apiErr.Error(), "token") {
		t.Fatalf("错误文本泄露: %s", apiErr.Error())
	}
}

func TestDecodePreservesLargeIdentifiers(t *testing.T) {
	type idData struct {
		ListID *uint64 `json:"listid"`
	}
	raw, err := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": map[string]any{"listid": json.Number("9007199254740995")}})
	if err != nil {
		t.Fatal(err)
	}
	got, apiErr := Decode[idData](raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.ListID == nil || *got.ListID != 9007199254740995 {
		t.Fatalf("listid=%v", got.ListID)
	}
}
