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
