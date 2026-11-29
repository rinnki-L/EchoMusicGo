package jsonutil

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// 对齐 response.rs:310-335：空列表容器不连坐父记录。
func TestEmptyListContainersDoNotRejectParentRecord(t *testing.T) {
	type Lists struct {
		Tags []string `json:"tags"`
	}
	for _, body := range []string{
		`{}`,
		`{"tags":null}`,
		`{"tags":[]}`,
		`{"tags":{}}`,
	} {
		var lists Lists
		if err := Decode([]byte(body), &lists); err != nil {
			t.Fatalf("%s: 解码失败: %v", body, err)
		}
		if len(lists.Tags) != 0 {
			t.Errorf("%s: tags 应为空, 得到 %v", body, lists.Tags)
		}
	}
	var lists Lists
	if err := Decode([]byte(`{"tags":["known"]}`), &lists); err != nil {
		t.Fatal(err)
	}
	if len(lists.Tags) != 1 || lists.Tags[0] != "known" {
		t.Errorf("tags = %v", lists.Tags)
	}
	// 非空对象与不可读条目绝不能被悄悄抹掉（response.rs:331-334）。
	for _, body := range []string{`{"tags":{"unknown":"value"}}`, `{"tags":[{}]}`} {
		var lists Lists
		if err := Decode([]byte(body), &lists); err == nil {
			t.Errorf("%s: 应报错", body)
		}
	}
}

// 对齐 response.rs:337-361：精确标量与未知邻居互不影响。
type factsFixture struct {
	Duration *uint64             `json:"duration"`
	Flag     *bool               `json:"flag"`
	Map      *map[string]*uint64 `json:"map"`
}

func TestExactScalarsAndUnknownNeighbors(t *testing.T) {
	body := `{"duration":"1.25","flag":99,"map":{"known":"2.8162962909184e14","other":{"format":"future"}},"ignored":{"x":1}}`
	var facts factsFixture
	if err := Decode([]byte(body), &facts); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if facts.Duration != nil {
		t.Errorf("duration 应为 nil（未知即未知）, 得到 %d", *facts.Duration)
	}
	if facts.Flag != nil {
		t.Errorf("flag 应为 nil, 得到 %v", *facts.Flag)
	}
	if facts.Map == nil {
		t.Fatal("map 应保留")
	}
	if got, ok := (*facts.Map)["known"]; !ok || got == nil || *got != 281629629091840 {
		t.Errorf(`map["known"] = %v`, (*facts.Map)["known"])
	}
	if entry, ok := (*facts.Map)["other"]; !ok || entry != nil {
		t.Errorf(`map["other"] 应为 nil 条目且键保留, 得到 %v`, entry)
	}
	// 已知字段不可解码时必须失败（严格标量）。
	var strict struct {
		N uint64 `json:"n"`
	}
	if err := Decode([]byte(`{"n":"abc"}`), &strict); err == nil {
		t.Error("严格标量坏值应报错")
	}
	// null → 可选字段 nil、严格标量失败。
	var optional factsFixture
	if err := Decode([]byte(`{"duration":null}`), &optional); err != nil {
		t.Errorf("null 可选字段不应失败: %v", err)
	}
	var required struct {
		N uint64 `json:"n"`
	}
	if err := Decode([]byte(`{"n":null}`), &required); err == nil {
		t.Error("null 必填标量应报错（response_properties.rs acknowledgement 语义）")
	}
}

// 对齐 response_properties.rs:38-42：未知可选事实保持未知。
func TestUnknownOptionalFactStaysUnknown(t *testing.T) {
	var fact struct {
		Value *uint64 `json:"value"`
	}
	if err := Decode([]byte(`{"value":"unparseable-text"}`), &fact); err != nil {
		t.Fatalf("可选字段坏值不应连坐: %v", err)
	}
	if fact.Value != nil {
		t.Error("坏值必须保持 nil")
	}
}

// 大整数在数字形态下也必须精确（不经过 float64）。
func TestLargeNumbersStayExact(t *testing.T) {
	var page struct {
		Total *uint64 `json:"total"`
		Rank  *uint32 `json:"rank"`
		Small *int64  `json:"small"`
	}
	body := `{"total":18446744073709551615,"rank":"4294967295","small":-9223372036854775808}`
	if err := Decode([]byte(body), &page); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if page.Total == nil || *page.Total != math.MaxUint64 {
		t.Errorf("total = %v", page.Total)
	}
	if page.Rank == nil || *page.Rank != math.MaxUint32 {
		t.Errorf("rank = %v", page.Rank)
	}
	if page.Small == nil || *page.Small != math.MinInt64 {
		t.Errorf("small = %v", page.Small)
	}
	// 越界必须报错而非截断
	var over struct {
		Rank *uint32 `json:"rank"`
	}
	if err := Decode([]byte(`{"rank":"4294967296"}`), &over); err == nil {
		t.Error("u32 溢出应报错")
	}
}

// #[serde(flatten)] → Go 匿名嵌入：平铺键直接命中内层字段。
func TestEmbeddedFlatten(t *testing.T) {
	type Inner struct {
		Hash string `json:"hash"`
	}
	type Outer struct {
		Inner
		Title string `json:"title"`
	}
	var outer Outer
	if err := Decode([]byte(`{"hash":"abc","title":"晴天"}`), &outer); err != nil {
		t.Fatal(err)
	}
	if outer.Hash != "abc" || outer.Title != "晴天" {
		t.Errorf("flatten 解码不完整: %+v", outer)
	}
}

func TestRawMessageAndInterface(t *testing.T) {
	var out struct {
		Ext     json.RawMessage `json:"ext"`
		Unknown any             `json:"unknown"`
	}
	body := `{"ext":{"big":2.8162962909184e+14},"unknown":{"a":[1,"x"]}}`
	if err := Decode([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	if string(out.Ext) != `{"big":2.8162962909184e+14}` {
		t.Errorf("RawMessage 应保留原始 token: %s", out.Ext)
	}
	if _, ok := out.Unknown.(map[string]any); !ok {
		t.Errorf("any 字段应保留 IR: %#v", out.Unknown)
	}
}

// 错误信息只含字段路径，绝不携带响应值本身。
func TestDecodeErrorCarriesNoValues(t *testing.T) {
	var out struct {
		Items []struct {
			Hash string `json:"hash"`
		} `json:"items"`
	}
	err := Decode([]byte(`{"items":[{"hash":"ok"},{"hash":{}}]}`), &out)
	if err == nil {
		t.Fatal("应报错")
	}
	msg := err.Error()
	if !strings.Contains(msg, "items[1]") {
		t.Errorf("错误应带路径 items[1]: %s", msg)
	}
	if strings.Contains(msg, "ok") {
		t.Errorf("错误不得携带值: %s", msg)
	}
}

// FromValue ≙ from_value。
func TestFromValue(t *testing.T) {
	root, err := Parse([]byte(`{"tags":["a"],"total":"18446744073709551615"}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Tags  []string `json:"tags"`
		Total *uint64  `json:"total"`
	}
	if err := FromValue(root, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Tags) != 1 || out.Total == nil || *out.Total != math.MaxUint64 {
		t.Errorf("FromValue 结果不对: %+v", out)
	}
}

func TestDropConsumedKeys(t *testing.T) {
	root, _ := Parse([]byte(`{"trans_param":{"ogg_128_hash":"h","keep":"k"},"other":1}`))
	DropConsumedKeys(root, "trans_param", "ogg_128_hash")
	m := root.(map[string]any)
	tp := m["trans_param"].(map[string]any)
	if _, exists := tp["ogg_128_hash"]; exists {
		t.Error("consumed key 应被移除")
	}
	if tp["keep"] != "k" {
		t.Errorf("剩余键应原样保留: %#v", tp)
	}
	// 缺失容器不产生改动，非对象路径不 panic
	DropConsumedKeys(root, "missing.path", "a")
	DropConsumedKeys(root, "other.deeper", "a")
	DropConsumedKeys(nil, "a", "b")
	if _, ok := m["other"].(json.Number); !ok {
		t.Errorf("剩余键应原样保留为 IR: %#v", m["other"])
	}
}
