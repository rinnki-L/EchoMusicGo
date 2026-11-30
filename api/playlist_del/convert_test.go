package playlist_del

import (
	"testing"

	"probe/apierr"
)

func TestConvertUsesResponseListItem(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"pre_total_ver":41,"total_ver":42,"list_count":6,"info":[{"listid":777,"status":1,"code":0}]}}`)
	got, apiErr := Convert(raw, 6409645)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.CloudListID == nil || *got.CloudListID != 777 {
		t.Fatalf("cloud_list_id=%v", got.CloudListID)
	}
	if got.UserID == nil || *got.UserID != 900001 ||
		got.PreviousTotalRevision == nil || *got.PreviousTotalRevision != 41 ||
		got.TotalRevision == nil || *got.TotalRevision != 42 ||
		got.PlaylistCount == nil || *got.PlaylistCount != 6 {
		t.Fatalf("版本/计数不符: %+v", got)
	}
	if got.ProviderStatus == nil || *got.ProviderStatus != 1 {
		t.Fatalf("provider_status=%v", got.ProviderStatus)
	}
	if got.ResourceCode == nil || *got.ResourceCode != 0 {
		t.Fatalf("resource_code=%v", got.ResourceCode)
	}
}

func TestConvertFallsBackToRequestedID(t *testing.T) {
	// info 缺失 / 首项无 listid → 回退请求 ID，不伪造服务端返回值。
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":{}}`,
		`{"status":1,"error_code":0,"data":{"info":[]}}`,

		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{"info":null}}`,
	} {
		got, apiErr := Convert([]byte(raw), 6409645)
		if apiErr != nil {
			t.Fatalf("%s: %v", raw, apiErr)
		}
		if got.CloudListID == nil || *got.CloudListID != 6409645 {
			t.Fatalf("%s: cloud_list_id=%v", raw, got.CloudListID)
		}
		if got.ProviderStatus != nil || got.ResourceCode != nil {
			t.Fatalf("%s: 不应伪造 provider 字段", raw)
		}
	}
}

func TestConvertKeepsProviderStatusWithoutListID(t *testing.T) {
	// info[0] 有 status 无 listid：cloud_list_id 回退，但 provider 事实原样保留。
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"info":[{"status":1}]}}`), 6409645)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.CloudListID == nil || *got.CloudListID != 6409645 {
		t.Fatalf("cloud_list_id=%v", got.CloudListID)
	}
	if got.ProviderStatus == nil || *got.ProviderStatus != 1 {
		t.Fatalf("provider_status=%v", got.ProviderStatus)
	}
	if got.ResourceCode != nil {
		t.Fatalf("resource_code 应 nil: %v", got.ResourceCode)
	}
}

func TestConvertErrorCodes(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":20017}`), 1); err == nil ||
		err.Kind != apierr.KindAuthentication || err.Code == nil || *err.Code != 20017 {
		t.Fatalf("20017 应 authentication: %v", err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":30203}`), 1); err == nil ||
		err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != 30203 {
		t.Fatalf("30203 应 business: %v", err)
	}
	for _, raw := range []string{`{"status":1}`, `{"status":1,"error_code":0,"data":"invalid"}`} {
		if _, err := Convert([]byte(raw), 1); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", raw, err)
		}
	}
}
