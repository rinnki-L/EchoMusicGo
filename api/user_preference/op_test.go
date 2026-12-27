package user_preference

import "testing"

func TestConvertPreservesWeightsAndUnknown(t *testing.T) {
	prefs, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"mode":"1","gender":"male","age":"20","lang":"{\"a\":0.5}","style":{"b":2},"song_lang":"not json"}}`))
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if prefs.RecommendationMode == nil || *prefs.RecommendationMode != "1" {
		t.Fatalf("mode=%v", prefs.RecommendationMode)
	}
	if prefs.Languages.Encoded == nil || *prefs.Languages.Encoded != `{"a":0.5}` {
		t.Fatalf("lang encoded=%v", prefs.Languages.Encoded)
	}
	if prefs.Languages.Weights["a"] != 0.5 {
		t.Fatalf("lang weights=%v", prefs.Languages.Weights)
	}
	if prefs.Styles.Weights["b"] != 2 {
		t.Fatalf("style weights=%v", prefs.Styles.Weights)
	}
	if prefs.Recommendation.Weights != nil {
		t.Fatalf("invalid encoding should stay nil, got %v", prefs.Recommendation.Weights)
	}
}

func TestBusinessFailure(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":9}`)); err == nil || err.Code == nil || *err.Code != 9 {
		t.Fatalf("want business 9, got %+v", err)
	}
}

func TestWeightVariants(t *testing.T) {
	prefs, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"mode":123,"gender":null,"lang":{},"style":"","song_lang":42}}`))
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if prefs.RecommendationMode != nil || prefs.Gender != nil {
		t.Fatalf("non-string mode/gender should be nil")
	}
	if prefs.Languages.Weights == nil || len(prefs.Languages.Weights) != 0 {
		t.Fatalf("empty object weights=%v", prefs.Languages.Weights)
	}
	if prefs.Styles.Weights == nil || len(prefs.Styles.Weights) != 0 {
		t.Fatalf("empty-string weights=%v", prefs.Styles.Weights)
	}
	if prefs.Recommendation.Encoded != nil {
		t.Fatalf("number should have nil encoded")
	}
}

func TestConvertRejectsNonObjectData(t *testing.T) {
	if _, err := Convert([]byte(`{"status":1,"error_code":0,"data":[]}`)); err == nil {
		t.Fatal("array data should decode-error")
	}
	if _, err := Convert([]byte(`not json`)); err == nil {
		t.Fatal("bad json should decode-error")
	}
}
