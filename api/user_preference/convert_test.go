package user_preference

import (
	"testing"

	"probe/apierr"
)

func TestConvertRawWeightsPreserved(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"mode":"song","gender":"1","age":"90","lang":"{\"1\":0.5,\"unknown\":2}","style":{"2":0.4,"3":0.6},"song_lang":"not-json"}}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.RecommendationMode == nil || *got.RecommendationMode != "song" {
		t.Fatalf("mode=%v", got.RecommendationMode)
	}
	if got.Gender == nil || *got.Gender != "1" || got.Age == nil || *got.Age != "90" {
		t.Fatalf("gender/age=%v/%v", got.Gender, got.Age)
	}
	// 字符串编码原样保留。
	if got.Languages.Encoded == nil || *got.Languages.Encoded != `{"1":0.5,"unknown":2}` {
		t.Fatalf("languages.encoded=%v", got.Languages.Encoded)
	}
	if got.Languages.Weights["1"] != 0.5 || got.Languages.Weights["unknown"] != 2 {
		t.Fatalf("languages.weights=%v", got.Languages.Weights)
	}
	// 对象形态编码成紧凑 JSON（Value::Object.to_string）。
	if got.Styles.Encoded == nil || *got.Styles.Encoded != `{"2":0.4,"3":0.6}` {
		t.Fatalf("styles.encoded=%v", got.Styles.Encoded)
	}
	if got.Styles.Weights["2"] != 0.4 || got.Styles.Weights["3"] != 0.6 {
		t.Fatalf("styles.weights=%v", got.Styles.Weights)
	}
	// 非法编码：保留 raw/encoded，weights 为 nil（不猜成空选择）。
	if got.Recommendation.Encoded == nil || *got.Recommendation.Encoded != "not-json" {
		t.Fatalf("recommendation.encoded=%v", got.Recommendation.Encoded)
	}
	if got.Recommendation.Weights != nil {
		t.Fatalf("非法编码 weights 应 nil: %v", got.Recommendation.Weights)
	}
	if got.Recommendation.Raw != "not-json" {
		t.Fatalf("raw 应原样保留: %#v", got.Recommendation.Raw)
	}
}

func TestConvertEmptyAndUnknownShapes(t *testing.T) {
	// 空串编码 → encoded="" 且 weights 空 map（Some(empty)）。
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"lang":""}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.Languages.Encoded == nil || *got.Languages.Encoded != "" {
		t.Fatalf("encoded=%v", got.Languages.Encoded)
	}
	if got.Languages.Weights == nil || len(got.Languages.Weights) != 0 {
		t.Fatalf("空编码 weights 应为空 map: %v", got.Languages.Weights)
	}
	// 数字 mode 不是字符串 → nil（from_value::<String> 失败）。
	got, apiErr = Convert([]byte(`{"status":1,"error_code":0,"data":{"mode":7,"lang":null}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.RecommendationMode != nil {
		t.Fatalf("数字 mode 应 nil: %v", *got.RecommendationMode)
	}
	if got.Languages.Encoded != nil || got.Languages.Raw != nil {
		t.Fatalf("null lang 应保持未知: %+v", got.Languages)
	}
	// 部分值不是数字 → 整个 weights 为 nil。
	got, apiErr = Convert([]byte(`{"status":1,"error_code":0,"data":{"style":"{\"1\":\"x\"}"}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.Styles.Weights != nil {
		t.Fatalf("坏权重应 nil: %v", got.Styles.Weights)
	}
}

func TestConvertErrors(t *testing.T) {
	// data 缺失 / null / 非对象 → decode（上游 from_value::<Data> 严格）。
	for _, raw := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":"invalid"}`,
		`{"status":1}`,
	} {
		if _, err := Convert([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", raw, err)
		}
	}
	// 业务失败：该端点只走 request::success，20017 也按 business。
	for _, code := range []int64{20017, 30001} {
		_, err := Convert([]byte(`{"status":0,"error_code":` + itoa(code) + `}`))
		if err == nil || err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != code {
			t.Fatalf("%d 应 business: %v", code, err)
		}
	}
}

func itoa(value int64) string {
	if value == 20017 {
		return "20017"
	}
	return "30001"
}
