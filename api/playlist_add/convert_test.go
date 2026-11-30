package playlist_add

import (
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":"900001","pre_total_ver":"41","total_ver":42,"list_count":7,"info":{"listid":6409645,"status":1,"code":206}}}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID == nil || *got.UserID != 900001 {
		t.Fatalf("user_id=%v", got.UserID)
	}
	if got.PreviousTotalRevision == nil || *got.PreviousTotalRevision != 41 {
		t.Fatalf("previous_total_revision=%v", got.PreviousTotalRevision)
	}
	if got.TotalRevision == nil || *got.TotalRevision != 42 {
		t.Fatalf("total_revision=%v", got.TotalRevision)
	}
	if got.PlaylistCount == nil || *got.PlaylistCount != 7 {
		t.Fatalf("playlist_count=%v", got.PlaylistCount)
	}
	if got.CloudListID == nil || *got.CloudListID != 6409645 {
		t.Fatalf("cloud_list_id=%v", got.CloudListID)
	}
	if got.ProviderStatus == nil || *got.ProviderStatus != 1 {
		t.Fatalf("provider_status=%v", got.ProviderStatus)
	}
	if got.ResourceCode == nil || *got.ResourceCode != 206 {
		t.Fatalf("resource_code=%v", got.ResourceCode)
	}
	if got.CoverURL != nil {
		t.Fatalf("cover_url 应为 nil: %v", *got.CoverURL)
	}
}

func TestConvertNullDataKeepsUnknownFacts(t *testing.T) {
	// data=null（收藏 ACK 可能如此）→ 全部保持未知，不伪造 ID/版本号。
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":null}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID != nil || got.CloudListID != nil || got.TotalRevision != nil ||
		got.PreviousTotalRevision != nil || got.PlaylistCount != nil ||
		got.ProviderStatus != nil || got.ResourceCode != nil || got.CoverURL != nil {
		t.Fatalf("null data 应全 nil: %+v", got)
	}
}

func TestConvertMissingInfo(t *testing.T) {
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"total_ver":9}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.CloudListID != nil || got.ProviderStatus != nil || got.ResourceCode != nil {
		t.Fatalf("info 缺失时嵌套字段应 nil: %+v", got)
	}
	if got.TotalRevision == nil || *got.TotalRevision != 9 {
		t.Fatalf("total_revision=%v", got.TotalRevision)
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
	// 坏信封与坏 data 根节点 → decode。
	for _, raw := range []string{`{"status":1}`, `{"status":1,"error_code":0,"data":"invalid"}`} {
		if _, err := Convert([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", raw, err)
		}
	}
}
