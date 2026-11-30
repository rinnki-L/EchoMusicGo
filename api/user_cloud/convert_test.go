package user_cloud

import (
	"testing"

	"probe/apierr"
)

func TestConvertPageNumericStringsAndExtensions(t *testing.T) {
	raw := []byte(`{
		"status": 1, "error_code": 0,
		"data": {
			"list_count": "3", "list_ver": 12, "used_size": 12345,
			"availble_size": "999999", "max_size": 1099511627776, "user_type": 5,
			"type_size": {"mp3": 100, "flac": null},
			"list": [
				{
					"kv_id": 111, "album_audio_id": 38232532, "kmr_album_audio_id": null,
					"audio_id": 978806, "hash": "HASH1", "hash_std": "STD1",
					"name": "歌手 - 歌曲名.mp3", "size": "1152044", "timelen": 240000,
					"bitrate": 320, "add_time": 1700000000, "sort_order": 0, "ext": "mp3",
					"mvtype": null, "mvid": "", "mvhash": "", "mvtrack": "",
					"author_name": "ignored",
					"authors": [{"author_id": 9, "author_name": "歌手", "is_publish": 1,
						"sizable_avatar": "http://av/{size}.jpg", "extra_author": "fa"}],
					"album_info": {"album_id": 42, "album_name": "专辑", "category": 1,
						"is_publish": 1, "publish_date": "2020-01-01",
						"sizable_cover": "http://c/{size}.jpg", "extra_album": true},
					"extra_row": "rv"
				},
				{"kv_id": 222, "name": "只有作者.mp3", "hash": "HASH2", "author_name": "某作者", "authors": null}
			]
		}
	}`)
	page, apiErr := Convert(raw, 1, 30)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if page.Page.Page == nil || *page.Page.Page != 1 || page.Page.PageSize == nil || *page.Page.PageSize != 30 {
		t.Fatalf("分页回显不符: %+v", page.Page)
	}
	if page.Counters.ListCount == nil || *page.Counters.ListCount != 3 {
		t.Fatalf("list_count=%v", page.Counters.ListCount)
	}
	if page.Page.Total == nil || *page.Page.Total != 3 {
		t.Fatalf("total=%v", page.Page.Total)
	}
	if page.Counters.AvailableBytes == nil || *page.Counters.AvailableBytes != 999999 {
		t.Fatalf("availble_size=%v", page.Counters.AvailableBytes)
	}
	if page.Counters.TypeSize == nil {
		t.Fatal("type_size 缺失")
	}
	if v, ok := (*page.Counters.TypeSize)["mp3"]; !ok || v == nil || *v != 100 {
		t.Fatalf("type_size[mp3]=%v", (*page.Counters.TypeSize)["mp3"])
	}
	if v, ok := (*page.Counters.TypeSize)["flac"]; !ok || v != nil {
		t.Fatalf("type_size[flac] 应为 nil 条目: ok=%v v=%v", ok, v)
	}
	if len(page.Page.Items) != 2 {
		t.Fatalf("items=%d", len(page.Page.Items))
	}

	item := page.Page.Items[0]
	if item.Song.ID != "38232532" {
		t.Fatalf("song.id=%q", item.Song.ID)
	}
	if item.Song.Title != "歌曲名" {
		t.Fatalf("title=%q", item.Song.Title)
	}
	if len(item.Song.Artists) != 1 || item.Song.Artists[0].ID == nil || *item.Song.Artists[0].ID != 9 || item.Song.Artists[0].Name != "歌手" {
		t.Fatalf("artists=%+v", item.Song.Artists)
	}
	if item.Song.AlbumID != "42" || item.Song.AlbumTitle == nil || *item.Song.AlbumTitle != "专辑" {
		t.Fatalf("album=%q / %v", item.Song.AlbumID, item.Song.AlbumTitle)
	}
	if item.Song.CoverURL != "http://c/240.jpg" {
		t.Fatalf("cover=%q", item.Song.CoverURL)
	}
	if item.FileID == nil || *item.FileID != 111 || item.SizeBytes == nil || *item.SizeBytes != 1152044 {
		t.Fatalf("file/size=%v/%v", item.FileID, item.SizeBytes)
	}
	if len(item.Metadata.Artists) != 1 || item.Metadata.Artists[0].AvatarURL == nil || *item.Metadata.Artists[0].AvatarURL != "http://av/240.jpg" {
		t.Fatalf("metadata artists=%+v", item.Metadata.Artists)
	}
	ext, ok := item.ProviderExtension.(map[string]any)
	if !ok {
		t.Fatalf("provider_extension=%T", item.ProviderExtension)
	}
	if ext["extra_row"] != "rv" {
		t.Fatalf("extra_row=%v", ext["extra_row"])
	}
	albumExt, ok := ext["album_info"].(map[string]any)
	if !ok || albumExt["extra_album"] != true {
		t.Fatalf("album_info ext=%v", ext["album_info"])
	}
	authorExt, ok := ext["authors"].([]any)
	if !ok || len(authorExt) != 1 {
		t.Fatalf("authors ext=%v", ext["authors"])
	}
	if am, ok := authorExt[0].(map[string]any); !ok || am["extra_author"] != "fa" {
		t.Fatalf("author extra=%v", authorExt[0])
	}

	// 第二行：authors=null → 用 author_name 展示，无 ID；无 album_audio_id → song.id 空。
	second := page.Page.Items[1]
	if len(second.Song.Artists) != 1 || second.Song.Artists[0].ID != nil || second.Song.Artists[0].Name != "某作者" {
		t.Fatalf("second artists=%+v", second.Song.Artists)
	}
	if second.Song.ID != "" || second.Song.AlbumTitle != nil {
		t.Fatalf("second song=%+v", second.Song)
	}
	if second.ProviderExtension != nil {
		t.Fatalf("second provider_extension 应为 nil: %v", second.ProviderExtension)
	}
	if second.Song.Title != "只有作者" {
		t.Fatalf("second title=%q", second.Song.Title)
	}
}

func TestConvertBeyondListIsEmptyPage(t *testing.T) {
	// error_code==20010 优先于 success，即使 status!=1 也不报错。
	for _, body := range []string{
		`{"status":1,"error_code":20010,"data":""}`,
		`{"status":0,"error_code":20010,"data":""}`,
	} {
		page, apiErr := Convert([]byte(body), 3, 20)
		if apiErr != nil {
			t.Fatalf("20010 不应报错: %v (%s)", apiErr, body)
		}
		if len(page.Page.Items) != 0 || page.Page.Total != nil {
			t.Fatalf("20010 应为空页: %+v", page.Page)
		}
		if page.Page.Page == nil || *page.Page.Page != 3 || page.Page.PageSize == nil || *page.Page.PageSize != 20 {
			t.Fatalf("分页回显不符: %+v", page.Page)
		}
	}
}

func TestConvertAuthAndBusiness(t *testing.T) {
	_, apiErr := Convert([]byte(`{"status":0,"error_code":20017}`), 1, 30)
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication || apiErr.Code == nil || *apiErr.Code != 20017 {
		t.Fatalf("应 authentication(20017): %v", apiErr)
	}

	_, apiErr = Convert([]byte(`{"status":0,"error_code":20001,"msg":"x"}`), 1, 30)
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 20001 {
		t.Fatalf("应 business(20001): %v", apiErr)
	}
	// 错误文本不得含 URL/token/签名。
	for _, secret := range []string{"token", "http", "signature", "key="} {
		if containsFold(apiErr.Error(), secret) {
			t.Fatalf("错误文本泄露 %q: %s", secret, apiErr.Error())
		}
	}
}

func TestConvertMissingAndNullData(t *testing.T) {
	// 成功但 data 缺失/null：上游 from_value::<Data> 失败 → decode。
	for _, body := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":null}`,
	} {
		_, apiErr := Convert([]byte(body), 1, 30)
		if apiErr == nil || apiErr.Kind != apierr.KindDecode {
			t.Fatalf("data 缺失应 decode: %v (%s)", apiErr, body)
		}
	}
	// data 为对象但 list 为 null/空对象 → 空 items，不报错。
	for _, body := range []string{
		`{"status":1,"error_code":0,"data":{"list":null,"list_count":0}}`,
		`{"status":1,"error_code":0,"data":{"list":{},"list_count":0}}`,
		`{"status":1,"error_code":0,"data":{"list_count":0}}`,
	} {
		page, apiErr := Convert([]byte(body), 1, 30)
		if apiErr != nil {
			t.Fatalf("空 list 不应报错: %v (%s)", apiErr, body)
		}
		if len(page.Page.Items) != 0 {
			t.Fatalf("应空 items: %+v", page.Page.Items)
		}
	}
}

func TestTransportParamsNoPlaintextAccount(t *testing.T) {
	id := identityFixture()
	params := TransportParams(id, 1700000000, "PORTRAIT")
	if params["appid"] != "3116" || params["clientver"] != "11440" {
		t.Fatalf("params=%v", params)
	}
	if params["mid"] != id.MID || params["p"] != "PORTRAIT" || params["clienttime"] != "1700000000" {
		t.Fatalf("params=%v", params)
	}
	for _, excluded := range []string{"token", "userid", "t1", "dfid", "signature", "uuid"} {
		if _, ok := params[excluded]; ok {
			t.Fatalf("params 泄露 %s: %v", excluded, params)
		}
	}
}
