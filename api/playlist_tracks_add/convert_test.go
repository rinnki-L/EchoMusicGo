package playlist_tracks_add

import (
	"testing"

	"probe/apierr"
)

func TestConvertOutcomesAndReplacement(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"listid":6409645,"status":1,"pre_list_ver":10,"list_ver":11,"count":213,"info":[{"fileid":0,"mixsongid":39691125,"code":206},{"fileid":123,"mixsongid":39691126,"code":0}],"del_fileids":[111,"222",null]}}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.UserID == nil || *got.UserID != 900001 || got.CloudListID == nil || *got.CloudListID != 6409645 {
		t.Fatalf("身份字段不符: %+v", got)
	}
	if got.ProviderStatus == nil || *got.ProviderStatus != 1 ||
		got.PreviousRevision == nil || *got.PreviousRevision != 10 ||
		got.Revision == nil || *got.Revision != 11 ||
		got.SongCount == nil || *got.SongCount != 213 {
		t.Fatalf("版本字段不符: %+v", got)
	}
	// 逐条 code 原样保留，不当第二层错误码。
	if got.Outcomes == nil || len(*got.Outcomes) != 2 {
		t.Fatalf("outcomes=%v", got.Outcomes)
	}
	first := (*got.Outcomes)[0]
	if first.FileID == nil || *first.FileID != 0 || first.SongID == nil || *first.SongID != 39691125 ||
		first.ResourceCode == nil || *first.ResourceCode != 206 || first.Position != nil {
		t.Fatalf("outcome[0]=%+v", first)
	}
	// del_fileids 逐条 .ok()：数字保留，字符串与 null → nil。
	if got.ReplacedFileIDs == nil || len(*got.ReplacedFileIDs) != 3 {
		t.Fatalf("replaced=%v", got.ReplacedFileIDs)
	}
	ids := *got.ReplacedFileIDs
	if ids[0] == nil || *ids[0] != 111 || ids[1] != nil || ids[2] != nil {
		t.Fatalf("replaced=%v", ids)
	}
}

func TestConvertUnknownReplacementMetadata(t *testing.T) {
	// 缺失 / 非数组形态 → nil（未知，不是写失败）。
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":{"listid":1}}`,
		`{"status":1,"error_code":0,"data":{"listid":1,"del_fileids":{}}}`,
		`{"status":1,"error_code":0,"data":null}`,
	} {
		got, apiErr := Convert([]byte(raw))
		if apiErr != nil {
			t.Fatalf("%s: %v", raw, apiErr)
		}
		if got.ReplacedFileIDs != nil {
			t.Fatalf("%s: replaced 应 nil", raw)
		}
		// outcomes 恒为 Some（即使是空列表）。
		if got.Outcomes == nil || len(*got.Outcomes) != 0 {
			t.Fatalf("%s: outcomes=%v", raw, got.Outcomes)
		}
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
