package playlist_tracks_sort

import (
	"testing"

	"probe/apierr"
)

func TestConvertOutcomes(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"listid":6409645,"status":1,"pre_list_ver":10,"list_ver":11,"count":2,"info":[{"sort":0,"fileid":222,"code":0},{"sort":1,"fileid":111,"code":0}]}}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID == nil || *got.UserID != 900001 || got.CloudListID == nil || *got.CloudListID != 6409645 ||
		got.ProviderStatus == nil || *got.ProviderStatus != 1 ||
		got.PreviousRevision == nil || *got.PreviousRevision != 10 ||
		got.Revision == nil || *got.Revision != 11 ||
		got.SongCount == nil || *got.SongCount != 2 {
		t.Fatalf("字段不符: %+v", got)
	}
	if got.Outcomes == nil || len(*got.Outcomes) != 2 {
		t.Fatalf("outcomes=%v", got.Outcomes)
	}
	// 返回顺序 = 响应顺序（fileid 222 在前），与请求顺序无关。
	first := (*got.Outcomes)[0]
	if first.FileID == nil || *first.FileID != 222 || first.Position == nil || *first.Position != 0 ||
		first.SongID != nil || first.ResourceCode == nil || *first.ResourceCode != 0 {
		t.Fatalf("outcome[0]=%+v", first)
	}
	if got.ReplacedFileIDs != nil {
		t.Fatalf("replaced 应 nil: %v", got.ReplacedFileIDs)
	}
}

func TestConvertNullData(t *testing.T) {
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":null}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.Outcomes == nil || len(*got.Outcomes) != 0 {
		t.Fatalf("outcomes 应为空列表: %v", got.Outcomes)
	}
	if got.CloudListID != nil || got.Revision != nil {
		t.Fatalf("null data 应未知: %+v", got)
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
