package playlist_tracks_del

import (
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"listid":6409645,"status":1,"pre_list_ver":10,"list_ver":11,"count":212}}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID == nil || *got.UserID != 900001 ||
		got.CloudListID == nil || *got.CloudListID != 6409645 ||
		got.ProviderStatus == nil || *got.ProviderStatus != 1 ||
		got.PreviousRevision == nil || *got.PreviousRevision != 10 ||
		got.Revision == nil || *got.Revision != 11 ||
		got.SongCount == nil || *got.SongCount != 212 {
		t.Fatalf("字段不符: %+v", got)
	}
	if got.Outcomes != nil || got.ReplacedFileIDs != nil {
		t.Fatalf("该端点不应有 outcomes/replaced: %+v", got)
	}
}

func TestConvertNullDataKeepsUnknown(t *testing.T) {
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":null}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID != nil || got.CloudListID != nil || got.ProviderStatus != nil ||
		got.PreviousRevision != nil || got.Revision != nil || got.SongCount != nil {
		t.Fatalf("null data 应全 nil: %+v", got)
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
