package rankcatalog

import (
	"encoding/json"
	"testing"

	"probe/apierr"
	"probe/domain"
)

func TestConvertListBasic(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[
		{"rankid":1,"rankname":"飙升榜","imgurl":"https://i/{size}.jpg","intro":"说明",
		 "update_frequency":"每天","ranktype":2,"rank_id_publish_date":"2026-01-01"},
		{"rankid":2,"rankname":"新歌榜"}
	]}}`)
	got, err := ConvertList(raw, "list")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0].ID == nil || *got[0].ID != 1 || got[0].Title != "飙升榜" {
		t.Fatalf("rank=%+v", got[0])
	}
	// CoverURL 做 {size}→240 替换（domain.CoverURL）。
	if got[0].CoverURL != "https://i/240.jpg" {
		t.Errorf("cover_url=%q", got[0].CoverURL)
	}
	if got[0].Description != "说明" || got[0].UpdateFrequency != "每天" {
		t.Errorf("rank=%+v", got[0])
	}
	if got[0].PublishedAt == nil || *got[0].PublishedAt != "2026-01-01" {
		t.Errorf("published_at=%v", got[0].PublishedAt)
	}
	if got[0].Category == nil || *got[0].Category != 2 {
		t.Errorf("category=%v", got[0].Category)
	}
	// 缺字段 → 零值；可选指针为 nil。
	if got[1].ID == nil || *got[1].ID != 2 || got[1].Title != "新歌榜" {
		t.Fatalf("rank=%+v", got[1])
	}
	if got[1].PublishedAt != nil || got[1].Category != nil || got[1].CoverURL != "" {
		t.Errorf("缺字段应保持零值: %+v", got[1])
	}
}

func TestConvertListKeySelection(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[{"rankname":"L"}],"info":[{"rankname":"I"}]}}`)
	list, err := ConvertList(raw, "list")
	if err != nil {
		t.Fatal(err)
	}
	info, err := ConvertList(raw, "info")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Title != "L" {
		t.Fatalf("list=%+v", list)
	}
	if len(info) != 1 || info[0].Title != "I" {
		t.Fatalf("info=%+v", info)
	}
	// 不存在的键 → 空结果，不报错。
	none, err := ConvertList(raw, "missing")
	if err != nil {
		t.Fatal(err)
	}
	if none == nil || len(none) != 0 {
		t.Fatalf("missing=%+v（应为空 slice）", none)
	}
}

func TestConvertListEmptyAndMissingData(t *testing.T) {
	// data 缺失 → serde default（Value::Null）… 上游 rank_list::convert 对
	// `data` 缺失同样失败；只有 `data:{}` 或空 list 才得到空结果。
	for _, raw := range []string{
		`{"status":1,"errcode":0,"data":{}}`,
		`{"status":1,"errcode":0,"data":{"list":[]}}`,
		`{"status":1,"errcode":0,"data":{"list":null}}`,
	} {
		got, err := ConvertList([]byte(raw), "list")
		if err != nil {
			t.Fatalf("raw=%s: %v", raw, err)
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("raw=%s: got=%+v（应为空 slice）", raw, got)
		}
	}
}

func TestConvertListStatusErrors(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantCode int64
	}{
		{"status=0", `{"status":0,"errcode":5,"data":{}}`, 5},
		{"status=1 但 errcode 非 0", `{"status":1,"errcode":5,"data":{}}`, 5},
		// 上游 ErrcodeEnvelope 的 status 走 scalar 且无 default，缺键即 decode；
		// 当前本地匿名信封 + jsonutil.Decode 宽容成零值 → business(0)。已报差异。
		{"缺 status", `{"errcode":0,"data":{}}`, 0},
	}
	for _, c := range cases {
		_, err := ConvertList([]byte(c.raw), "list")
		if err == nil {
			t.Fatalf("%s: 期望失败", c.name)
		}
		apiErr, ok := err.(*apierr.ApiError)
		if !ok {
			t.Fatalf("%s: 错误类型=%T", c.name, err)
		}
		if apiErr.Kind != apierr.KindBusiness {
			t.Errorf("%s: kind=%q", c.name, apiErr.Kind)
		}
		if apiErr.Code == nil || *apiErr.Code != c.wantCode {
			t.Errorf("%s: code=%v want %d", c.name, apiErr.Code, c.wantCode)
		}
	}
}

// data 为 null 或缺失 → decode 错误（上游 from_value::<Data>(Null) 同样失败，
// 不是"空列表"）。与 protocol.rs:260-267 的 `data:{}` 空内容页区分开。
func TestConvertListNullDataIsDecodeError(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"errcode":0,"data":null}`,
		`{"status":1,"errcode":0}`,
	} {
		_, err := ConvertList([]byte(raw), "list")
		if err == nil {
			t.Fatalf("raw=%s 期望 decode 失败", raw)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindDecode {
			t.Fatalf("raw=%s err=%v，期望 decode", raw, err)
		}
	}
}

func TestConvertListMalformed(t *testing.T) {
	for _, raw := range []string{``, `not json`, `{"status":"x"}`} {
		_, err := ConvertList([]byte(raw), "list")
		if err == nil {
			t.Fatalf("raw=%q 期望失败", raw)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindDecode {
			t.Fatalf("raw=%q err=%v，期望 decode", raw, err)
		}
	}
}

// 根节点是数组时上游信封解码失败（decode）；当前实现用本地匿名信封 +
// jsonutil.Decode 宽容掉根形状，落到 business(0)。已报差异，钉住现状。
func TestConvertListRootArrayDocumentsDeviation(t *testing.T) {
	_, err := ConvertList([]byte(`[]`), "list")
	if err == nil {
		t.Fatal("当前实现对根数组应报 business(0)")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 0 {
		t.Fatalf("err=%v（上游应为 decode）", err)
	}
}

// 上游 Data 是结构体，`data` 为数组时 from_value 失败 → decode；当前实现
// 把非对象 data 当"无条目"返回空 slice。已报差异，钉住现状。
func TestConvertListArrayDataDocumentsDeviation(t *testing.T) {
	got, err := ConvertList([]byte(`{"status":1,"errcode":0,"data":[]}`), "list")
	if err != nil {
		t.Fatalf("当前实现宽容数组 data，不应报错: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("got=%+v（上游应为 decode）", got)
	}
}

// 上游信封键是 errcode；当前匿名信封只声明了 errcode，但 data 里若只有
// error_code 键，error_code 会被忽略（保持零值）——这不是成功判定的一部分，
// 仅记录：两个键都写时以 errcode 为准。
func TestConvertListEnvelopeKeyIsErrcode(t *testing.T) {
	_, err := ConvertList([]byte(`{"status":0,"errcode":7,"error_code":0,"data":{}}`), "list")
	if err == nil {
		t.Fatal("errcode=7 应失败")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Code == nil || *apiErr.Code != 7 {
		t.Fatalf("err=%v（应以 errcode 为准）", err)
	}
}

func TestConvertListNumericText(t *testing.T) {
	// rankid 用字符串、ranktype 用字符串：数字字段宽容。
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[
		{"rankid":"7","rankname":123,"imgurl":"u","ranktype":"3"}
	]}}`)
	got, err := ConvertList(raw, "list")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got=%+v", got)
	}
	if got[0].ID == nil || *got[0].ID != 7 {
		t.Errorf("字符串 rankid 未解码: %v", got[0].ID)
	}
	if got[0].Title != "123" {
		t.Errorf("数字 rankname 未转文本: %q", got[0].Title)
	}
	if got[0].Category == nil || *got[0].Category != 3 {
		t.Errorf("字符串 ranktype 未解码: %v", got[0].Category)
	}
}

func TestRankJSONShape(t *testing.T) {
	rank := domain.Rank{Title: "t", CoverURL: "u"}
	// 可选字段 omitempty；必填字符串保留。
	raw, err := json.Marshal(rank)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"title":"t","cover_url":"u","description":"","update_frequency":""}`
	if string(raw) != want {
		t.Fatalf("json=%s want %s", raw, want)
	}
}
