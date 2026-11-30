package playlist_track_all_new

import (
	"encoding/json"
	"testing"

	"probe/apierr"
)

func successEnvelope(t *testing.T, data any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": data})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestConvertCloudTracksPrivilegeAndMilliseconds(t *testing.T) {
	// 对齐 contracts.rs:741-790：duration_ms=391810，privilege=10（media_privilege）。
	raw := successEnvelope(t, map[string]any{
		"info": []map[string]any{{
			"mixsongid":       "39691125",
			"hash":            "song-hash",
			"name":            "歌手 - 歌名.mp3",
			"timelen":         391810,
			"album_id":        "2603117",
			"albuminfo":       map[string]any{"id": 0, "name": ""},
			"singerinfo":      []map[string]any{{"id": 3520, "name": "歌手"}},
			"cover":           "http://img/{size}/c.jpg",
			"media_privilege": 10,
			"privilege":       1, // 公开歌单字段，必须忽略
			"fileid":          "12345",
			"sort":            "0",
			"media_pay_type":  3,
		}},
		"count": "1", "page": 1, "pagesize": "1",
		"userid": 900001, "listid": 900001, "list_ver": 979,
	})
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Page.Items) != 1 {
		t.Fatalf("items=%d", len(got.Page.Items))
	}
	item := got.Page.Items[0]
	if item.Song.DurationMS == nil || *item.Song.DurationMS != 391810 {
		t.Fatalf("duration_ms=%v", item.Song.DurationMS)
	}
	if item.Song.Privilege == nil || *item.Song.Privilege != 10 {
		t.Fatalf("privilege=%v, want media_privilege=10", item.Song.Privilege)
	}
	if item.Song.ID != "39691125" || item.Song.Title != "歌名" {
		t.Fatalf("song id/title 不符: %+v", item.Song)
	}
	if item.Song.AlbumTitle != nil {
		t.Fatalf("空 albuminfo.name 应为 nil: %v", item.Song.AlbumTitle)
	}
	if item.Metadata.AlbumDetailsID == nil || *item.Metadata.AlbumDetailsID != 0 {
		t.Fatalf("album_details_id=%v", item.Metadata.AlbumDetailsID)
	}
	if item.Metadata.PaymentType == nil || *item.Metadata.PaymentType != 3 {
		t.Fatalf("payment_type=%v", item.Metadata.PaymentType)
	}
	if got.CloudListID == nil || *got.CloudListID != 900001 {
		t.Fatalf("cloud_list_id=%v", got.CloudListID)
	}
	if got.Page.Total == nil || *got.Page.Total != 1 {
		t.Fatalf("total=%v", got.Page.Total)
	}
	if got.Page.PageSize == nil || *got.Page.PageSize != 1 {
		t.Fatalf("page_size=%v", got.Page.PageSize)
	}
}

func TestConvertNullEmptyAndErrorCode(t *testing.T) {
	// info=null → 空数组。
	raw := successEnvelope(t, map[string]any{"info": nil})
	got, err := Convert(raw)
	if err != nil || len(got.Page.Items) != 0 {
		t.Fatalf("null info 应空: %+v err=%v", got, err)
	}
	// error_code 20017 → authentication。
	if _, err := Convert([]byte(`{"status":0,"error_code":20017}`)); err == nil ||
		err.Kind != apierr.KindAuthentication || err.Code == nil || *err.Code != 20017 {
		t.Fatalf("20017 应 authentication: %v", err)
	}
	// 业务失败码保留。
	if _, err := Convert([]byte(`{"status":0,"error_code":30203}`)); err == nil ||
		err.Code == nil || *err.Code != 30203 {
		t.Fatalf("30203 映射失败: %v", err)
	}
	// 坏信封。
	if _, err := Convert([]byte(`{"status":1}`)); err == nil {
		t.Fatal("缺 error_code 应报错")
	}
}
