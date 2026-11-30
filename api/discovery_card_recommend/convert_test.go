package discovery_card_recommend

import (
	"encoding/json"
	"testing"
)

func TestConvertPassesProxyJSONVerbatim(t *testing.T) {
	raw := []byte(`{"data":{"x":1},"responses":[],"batch_count":0,"remaining":[]}`)
	got := Convert(raw)
	if string(got) != string(raw) {
		t.Fatalf("Convert 改写了代理 JSON: %s", got)
	}
	var decoded map[string]any
	if err := json.Unmarshal(got, &decoded); err != nil {
		t.Fatal(err)
	}
}
