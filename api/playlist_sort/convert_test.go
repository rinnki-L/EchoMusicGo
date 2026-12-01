package playlist_sort

import (
	"testing"

	"probe/apierr"
)

func TestConvertPositions(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"pre_total_ver":10,"total_ver":11,"list_count":2,"info":[{"listid":222,"type":0,"sort":0,"code":0},{"listid":111,"type":1,"sort":2,"code":7}]}}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID == nil || *got.UserID != 900001 ||
		got.PreviousTotalRevision == nil || *got.PreviousTotalRevision != 10 ||
		got.TotalRevision == nil || *got.TotalRevision != 11 ||
		got.PlaylistCount == nil || *got.PlaylistCount != 2 {
		t.Fatalf("字段不符: %+v", got)
	}
	if len(got.Positions) != 2 {
		t.Fatalf("positions=%d", len(got.Positions))
	}
	first := got.Positions[0]
	if first.CloudListID == nil || *first.CloudListID != 222 ||
		first.Kind == nil || *first.Kind != "owned" ||
		first.KindCode == nil || *first.KindCode != 0 ||
		first.Position == nil || *first.Position != 0 ||
		first.ResourceCode == nil || *first.ResourceCode != 0 {
		t.Fatalf("position[0]=%+v", first)
	}
	second := got.Positions[1]
	if second.Kind == nil || *second.Kind != "collected" || second.ResourceCode == nil || *second.ResourceCode != 7 {
		t.Fatalf("position[1]=%+v", second)
	}
}

func TestConvertUnknownKindCode(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"info":[{"listid":1,"type":9,"sort":3}]}}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got.Positions) != 1 || got.Positions[0].Kind != nil || got.Positions[0].KindCode == nil || *got.Positions[0].KindCode != 9 {
		t.Fatalf("未知 kind 应为 nil Kind 保留 kind_code: %+v", got.Positions)
	}
}

func TestConvertNullData(t *testing.T) {
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":null}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got == nil || len(got.Positions) != 0 {
		t.Fatalf("null data 应空 positions: %+v", got)
	}
}

func TestConvertErrorCodes(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":20017}`)); err == nil ||
		err.Kind != apierr.KindAuthentication || err.Code == nil || *err.Code != 20017 {
		t.Fatalf("20017 应 authentication: %v", err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":30001}`)); err == nil ||
		err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != 30001 {
		t.Fatalf("30001 应 business: %v", err)
	}
	for _, raw := range []string{`{"status":1}`, `{"status":1,"error_code":0,"data":"invalid"}`} {
		if _, err := Convert([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", raw, err)
		}
	}
}
