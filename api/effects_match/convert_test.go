package effects_match

import "testing"

func TestConvertCommonPresent(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"common":{"model":"Buds","model_icon":"https://i/{size}/m.png","is_unlocked":1,"sound":{"id":77,"sound":"https://a/x.wav"}}}}`)
	e, err := Convert(raw)
	if err != nil || e == nil {
		t.Fatalf("convert: %v %v", e, err)
	}
	if e.ID != 77 || e.Name != "Buds" || e.Source != "headphone" || e.IconURL != "https://i/240/m.png" {
		t.Fatalf("effect=%+v", e)
	}
}

func TestConvertCommonAbsent(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"errcode":0}`,
		`{"status":1,"errcode":0,"data":null}`,
		`{"status":1,"errcode":0,"data":{}}`,
		`{"status":1,"errcode":0,"data":{"common":null}}`,
	} {
		e, err := Convert([]byte(raw))
		if err != nil || e != nil {
			t.Fatalf("raw=%s got %v %v", raw, e, err)
		}
	}
}

func TestConvertBusinessError(t *testing.T) {
	if _, err := Convert([]byte(`{"status":2,"errcode":35005}`)); err == nil {
		t.Fatal("business error should fail")
	}
}
