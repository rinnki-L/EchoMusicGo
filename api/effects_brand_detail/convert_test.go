package effects_brand_detail

import (
	"testing"

	"probe/apierr"
)

func TestConvertHeadphones(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"total":1,"list":[
		{"model":"WH-1000XM5","model_icon":"https://i/{size}/m.png","is_unlocked":1,"sound":{"id":5753,"sound":"https://a/x.wav"}},
		{"model":"Locked","sound":{"id":9},"is_unlocked":0}
	]}}`)
	page, err := Convert(raw, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != 5753 || page.Items[0].Name != "WH-1000XM5" {
		t.Fatalf("items=%+v", page.Items)
	}
	if page.Items[0].Source != "headphone" || page.Items[0].IconURL != "https://i/240/m.png" {
		t.Fatalf("first=%+v", page.Items[0])
	}
	if page.Items[0].UnavailableReason != nil {
		t.Fatal("unlocked should be available")
	}
	if page.Items[1].UnavailableReason == nil {
		t.Fatal("is_unlocked=0 should be unavailable")
	}
}

func TestConvertHeadphonesBusinessError(t *testing.T) {
	_, err := Convert([]byte(`{"status":2,"errcode":35005}`), 1, 20)
	if ae, ok := err.(*apierr.ApiError); !ok || ae.Kind != apierr.KindBusiness {
		t.Fatalf("err=%v", err)
	}
}
