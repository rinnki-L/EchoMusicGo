package socialkit

import (
	"encoding/json"
	"testing"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

func ident() apiutil.Identity {
	return apiutil.Identity{UserID: 7, Token: "unit-test-token-plain", MID: "mid-1", DFID: "dfid-1"}
}

func TestRequireAccount(t *testing.T) {
	if err := RequireAccount(ident()); err != nil {
		t.Fatalf("完整身份不应报错: %v", err)
	}
	for _, id := range []apiutil.Identity{
		{Token: "t"},
		{UserID: 1},
	} {
		if err := RequireAccount(id); err == nil || err.Kind != apierr.KindAuthentication {
			t.Fatalf("%+v 应 authentication: %v", id, err)
		}
	}
}

func TestBoolean(t *testing.T) {
	if b := Boolean(u32(0)); b == nil || *b {
		t.Fatalf("0→false: %v", b)
	}
	if b := Boolean(u32(1)); b == nil || !*b {
		t.Fatalf("1→true: %v", b)
	}
	if b := Boolean(u32(9)); b != nil {
		t.Fatalf("9→nil: %v", b)
	}
	if b := Boolean(nil); b != nil {
		t.Fatalf("nil→nil: %v", b)
	}
}

func TestPortraitNonEmpty(t *testing.T) {
	a, err := Portrait("tok", 100)
	if err != nil || a == "" {
		t.Fatalf("Portrait: %q %v", a, err)
	}
	withTarget, err := PortraitWithTarget("tok", 100, 5)
	if err != nil || withTarget == "" {
		t.Fatalf("PortraitWithTarget: %v", err)
	}
}

func TestBodyFields(t *testing.T) {
	raw, err := Body(ident(), 1700000000)
	if err != nil {
		t.Fatalf("Body: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("body JSON: %v", err)
	}
	if m["userid"].(float64) != 7 || m["plat"].(float64) != 1 || m["clientver"].(float64) != 11440 ||
		m["appid"].(float64) != 3116 || m["mid"] != "mid-1" || m["dfid"] != "dfid-1" {
		t.Fatalf("body=%+v", m)
	}
	if m["p"] == "" || m["key"] == "" {
		t.Fatalf("p/key 缺失: %+v", m)
	}
	if _, err := Body(apiutil.Identity{Token: "t"}, 1); err == nil {
		t.Fatal("未登录应报错")
	}
}

func TestRelationBodyAndHeaders(t *testing.T) {
	raw, err := RelationBody(ident(), 88, 1700000000)
	if err != nil {
		t.Fatalf("RelationBody: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("body JSON: %v", err)
	}
	if m["userid"].(float64) != 7 || m["source"].(float64) != 0 || m["clientver"].(float64) != 11440 {
		t.Fatalf("body=%+v", m)
	}
	h := RelationHeaders(ident(), "relation.user.kugou.com")
	if h["x-router"] != "relation.user.kugou.com" || h["KG-FAKE"] != "7" || h["KG-FAKE-TYPE"] != "0,0" {
		t.Fatalf("headers=%+v", h)
	}
}

func TestStrictHelpers(t *testing.T) {
	obj := map[string]any{"a": json.Number("1"), "b": "2", "c": nil, "d": "bad"}
	if v, ok := StrictUint32(obj, "a"); !ok || v == nil || *v != 1 {
		t.Fatalf("a=%v %v", v, ok)
	}
	if v, ok := StrictUint32(obj, "b"); !ok || v == nil || *v != 2 {
		t.Fatalf("b=%v %v", v, ok)
	}
	if v, ok := StrictUint32(obj, "c"); !ok || v != nil {
		t.Fatalf("c=%v %v", v, ok)
	}
	if v, ok := StrictUint32(obj, "missing"); !ok || v != nil {
		t.Fatalf("missing=%v %v", v, ok)
	}
	if _, ok := StrictUint32(obj, "d"); ok {
		t.Fatal("坏值应 ok=false")
	}
	if v, ok := StrictInt64(obj, "a"); !ok || v == nil || *v != 1 {
		t.Fatalf("int a=%v %v", v, ok)
	}
}

func TestListObjects(t *testing.T) {
	got, err := ListObjects([]any{map[string]any{"userid": 1}}, "userid")
	if err != nil || len(got) != 1 {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if empty, err := ListObjects(nil, "userid"); err != nil || len(empty) != 0 {
		t.Fatalf("nil: %v %v", empty, err)
	}
	if _, err := ListObjects([]any{map[string]any{}}, "userid"); err == nil {
		t.Fatal("缺 required 键应错误")
	}
	if _, err := ListObjects([]any{1}, "userid"); err == nil {
		t.Fatal("非对象元素应错误")
	}
	if _, err := ListObjects("x", "userid"); err == nil {
		t.Fatal("非数组应错误")
	}
}

func TestParseEnvelope(t *testing.T) {
	obj, apiErr := ParseEnvelope([]byte(`{"status":1,"error_code":0,"data":{"k":1}}`))
	if apiErr != nil {
		t.Fatalf("err=%v", apiErr)
	}
	if u, ok := jsonutil.Unsigned(obj["k"]); !ok || u != 1 {
		t.Fatalf("obj=%v", obj)
	}
	if _, err := ParseEnvelope([]byte(`{"status":0,"error_code":42,"data":{}}`)); err == nil ||
		err.Kind != apierr.KindBusiness || *err.Code != 42 {
		t.Fatalf("business: %v", err)
	}
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":[]}`,
		`{"status":1,"error_code":0}`,
		`{"error_code":0,"data":{}}`,
	} {
		if _, err := ParseEnvelope([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}

func u32(v uint32) *uint32 { return &v }
