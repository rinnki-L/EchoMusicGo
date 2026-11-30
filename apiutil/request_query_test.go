package apiutil

import (
	"net/url"
	"strings"
	"testing"
)

// buildRawQuery 是实际发送的 query 串（保序 + 转义）；签名串用的参数值本身
// 不转义。这里锁住"端点参数原样进签名、只在发送时转义"的分工。
func TestBuildRawQueryEscapesValues(t *testing.T) {
	params := map[string]string{
		"keyword": "周杰伦 晴天&a=b",
		"page":    "1",
	}
	keys := []string{"keyword", "page"}
	raw := buildRawQuery(keys, params)
	if !strings.HasPrefix(raw, "keyword=") {
		t.Fatalf("应按给定顺序生成: %s", raw)
	}
	// 解码回来必须与参数原值一致（转义是无损的）。
	values, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatalf("query 无法解析: %s (%v)", raw, err)
	}
	if values.Get("keyword") != params["keyword"] {
		t.Fatalf("keyword 转义往返=%q want %q", values.Get("keyword"), params["keyword"])
	}
	if values.Get("page") != "1" {
		t.Fatalf("page=%q", values.Get("page"))
	}
	// 原始 & 与 = 必须被转义，否则会被当成参数分隔符。
	if strings.Count(raw, "&") != 1 {
		t.Fatalf("值里的 & 未转义: %s", raw)
	}
}

func TestBuildRawQueryKeepsOrder(t *testing.T) {
	params := map[string]string{"b": "2", "a": "1", "c": "3"}
	if got := buildRawQuery([]string{"c", "a", "b"}, params); got != "c=3&a=1&b=2" {
		t.Fatalf("order=%q", got)
	}
}

// 注册端点的固定顺序（request.rs:565-589）；其余 origin 按 key 排序。
func TestOrderedParameterKeys(t *testing.T) {
	params := map[string]string{
		"signature": "S", "p": "P", "platid": "1", "part": "1",
		"clienttime": "1", "clientver": "1", "appid": "3116",
		"uuid": "-", "mid": "m", "dfid": "d",
	}
	got := orderedParameterKeys(params, OriginRegistration)
	want := "dfid,mid,uuid,appid,clientver,clienttime,part,platid,p,signature"
	if strings.Join(got, ",") != want {
		t.Fatalf("registration order=%v want %s", got, want)
	}
	// 非注册 origin：字母序，signature 不特殊。
	got = orderedParameterKeys(params, OriginGateway)
	want = "appid,clienttime,clientver,dfid,mid,p,part,platid,signature,uuid"
	if strings.Join(got, ",") != want {
		t.Fatalf("gateway order=%v want %s", got, want)
	}
}

// 空值参数同样发送（上游 BTreeMap 不丢空值，例如 module=""）。
func TestOrderedParameterKeysKeepEmptyValues(t *testing.T) {
	params := map[string]string{"module": "", "hash": "h"}
	got := orderedParameterKeys(params, OriginGateway)
	if strings.Join(got, ",") != "hash,module" {
		t.Fatalf("keys=%v", got)
	}
	if raw := buildRawQuery(got, params); raw != "hash=h&module=" {
		t.Fatalf("raw=%q", raw)
	}
}
