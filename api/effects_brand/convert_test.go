package effects_brand

import (
	"testing"

	"probe/apierr"
)

func TestConvertBrands(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"total":2,"list":[
		{"brand_id":"77","brand":"Sony","logo":"https://i/{size}/b.png","model_count":5},
		{"brand_id":88,"brand":"Bose"}
	]}}`)
	page, err := Convert(raw, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("items=%d", len(page.Items))
	}
	if page.Items[0].ID != 77 || page.Items[0].Name != "Sony" || page.Items[0].IconURL != "https://i/240/b.png" {
		t.Fatalf("first=%+v", page.Items[0])
	}
	if page.Items[0].ModelCount == nil || *page.Items[0].ModelCount != 5 {
		t.Fatalf("model_count=%v", page.Items[0].ModelCount)
	}
	if page.Total == nil || *page.Total != 2 {
		t.Fatalf("total=%v", page.Total)
	}
}

func TestConvertBrandsEmptyData(t *testing.T) {
	page, err := Convert([]byte(`{"status":1,"errcode":0}`), 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("items=%v", page.Items)
	}
}

func TestConvertBrandsBusinessError(t *testing.T) {
	_, err := Convert([]byte(`{"status":2,"errcode":35005}`), 1, 20)
	ae, ok := err.(*apierr.ApiError)
	if !ok || ae.Kind != apierr.KindBusiness {
		t.Fatalf("err=%v", err)
	}
}
