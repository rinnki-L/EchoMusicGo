package playlist_update

import (
	"testing"

	"probe/apierr"
)

func TestConvertFullFacts(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"pre_total_ver":41,"total_ver":42,"list_count":7,"info":{"listid":6409645,"status":1,"code":0,"pic":"http://img/{size}/c.jpg"}}}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID == nil || *got.UserID != 900001 ||
		got.PreviousTotalRevision == nil || *got.PreviousTotalRevision != 41 ||
		got.TotalRevision == nil || *got.TotalRevision != 42 ||
		got.PlaylistCount == nil || *got.PlaylistCount != 7 {
		t.Fatalf("版本/计数不符: %+v", got)
	}
	if got.CloudListID == nil || *got.CloudListID != 6409645 ||
		got.ProviderStatus == nil || *got.ProviderStatus != 1 ||
		got.ResourceCode == nil || *got.ResourceCode != 0 {
		t.Fatalf("info 字段不符: %+v", got)
	}
	if got.CoverURL == nil || *got.CoverURL != "http://img/240/c.jpg" {
		t.Fatalf("cover_url=%v", got.CoverURL)
	}
}

func TestConvertEmptyPicStaysUnknown(t *testing.T) {
	// 空 pic / 缺 info / data=null → cover_url 必须 nil，不能猜路径。
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":{"info":{"pic":""}}}`,
		`{"status":1,"error_code":0,"data":{"info":{}}}`,
		`{"status":1,"error_code":0,"data":{"info":null}}`,
		`{"status":1,"error_code":0,"data":null}`,
	} {
		got, apiErr := Convert([]byte(raw))
		if apiErr != nil {
			t.Fatalf("%s: %v", raw, apiErr)
		}
		if got.CoverURL != nil {
			t.Fatalf("%s: cover_url 应 nil: %v", raw, *got.CoverURL)
		}
		if got.CloudListID != nil || got.ProviderStatus != nil || got.ResourceCode != nil {
			t.Fatalf("%s: 不应伪造 info 字段: %+v", raw, got)
		}
	}
}

func TestConvertBadPicTypeFallsBackToEmpty(t *testing.T) {
	// pic 是 response::text：对象形态 → 空串（不失败），cover_url 保持未知。
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"info":{"pic":{"x":1}}}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.CoverURL != nil {
		t.Fatalf("cover_url 应 nil: %v", *got.CoverURL)
	}
}

func TestConvertErrorCodes(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":20017}`)); err == nil ||
		err.Kind != apierr.KindAuthentication || err.Code == nil || *err.Code != 20017 {
		t.Fatalf("20017 应 authentication: %v", err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":30203}`)); err == nil ||
		err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != 30203 {
		t.Fatalf("30203 应 business: %v", err)
	}
	for _, raw := range []string{`{"status":1}`, `{"status":1,"error_code":0,"data":"invalid"}`} {
		if _, err := Convert([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", raw, err)
		}
	}
}
