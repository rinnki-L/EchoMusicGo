package user_history

import (
	"encoding/json"
	"testing"

	"probe/apierr"
)

// SAMPLE 对齐上游 user_history.rs:198-201 的脱敏样本：三行压成一行、
// 私密文本替换，64 位标识保持精确。
const sample = `{"status":1,"error_code":0,"data":{"userid":"9007199254741005","bp":"fixture-bp-1|0:fixture","bp_finished":"fixture-bp-1","has_more":1,"id":"","songs":[{"mxid":9007199254740993,"ot":1760000000,"op":1,"pc":7,"sr":0,"info":{"name":"示例歌曲","singername":"示例歌手","hash":"0123456789abcdef0123456789abcdef","size":4359930,"timelen":272457,"bitrate":128,"cover":"https://example.com/cover.png","mixsongid":9007199254740993,"album_id":9007199254740995,"audio_id":9007199254740997,"privilege":10,"level":1,"medistype":"flac","albuminfo":{"name":"示例专辑","id":9007199254740999}}}]}}`

func TestConvertSampleKeepsIdentifierPrecision(t *testing.T) {
	page, apiErr := Convert([]byte(sample))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if page.UserID != "9007199254741005" {
		t.Fatalf("user_id=%q", page.UserID)
	}
	if page.Cursor == nil || *page.Cursor != "fixture-bp-1|0:fixture" {
		t.Fatalf("cursor=%v", page.Cursor)
	}
	if page.HasMore == nil || !*page.HasMore {
		t.Fatalf("has_more=%v", page.HasMore)
	}
	if page.Finished == nil || *page.Finished {
		t.Fatalf("finished=%v", page.Finished)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items=%d", len(page.Items))
	}
	item := page.Items[0]
	if item.SongID != "9007199254740993" {
		t.Fatalf("song_id=%q", item.SongID)
	}
	if item.AlbumID == nil || *item.AlbumID != "9007199254740995" {
		t.Fatalf("album_id=%v", item.AlbumID)
	}
	if item.AudioID == nil || *item.AudioID != "9007199254740997" {
		t.Fatalf("audio_id=%v", item.AudioID)
	}
	if item.Name != "示例歌曲" || item.Artist != "示例歌手" || item.Album != "示例专辑" {
		t.Fatalf("item=%+v", item)
	}
	if item.DurationMS == nil || *item.DurationMS != 272457 {
		t.Fatalf("duration_ms=%v", item.DurationMS)
	}
	if item.Bitrate == nil || *item.Bitrate != 128 {
		t.Fatalf("bitrate=%v", item.Bitrate)
	}
	if item.PlayCount == nil || *item.PlayCount != 7 {
		t.Fatalf("play_count=%v", item.PlayCount)
	}
	if item.LastPlayedAt == nil || *item.LastPlayedAt != 1760000000 {
		t.Fatalf("last_played_at=%v", item.LastPlayedAt)
	}
}

func TestConvertFinishedPageKeepsEmptyCursor(t *testing.T) {
	page, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"userid":"9007199254741005","bp":"","bp_finished":"","has_more":0,"songs":[]}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if page.Finished == nil || !*page.Finished || page.HasMore == nil || *page.HasMore {
		t.Fatalf("finished/has_more 不符: %+v", page)
	}
	if len(page.Items) != 0 {
		t.Fatalf("items=%d", len(page.Items))
	}
	if page.Cursor == nil || *page.Cursor != "" {
		t.Fatalf("cursor=%v", page.Cursor)
	}
}

func TestConvertAuthFailure(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":20017,"data":null}`))
	if err == nil || err.Kind != apierr.KindAuthentication || err.Code == nil || *err.Code != 20017 {
		t.Fatalf("20017 应 authentication: %v", err)
	}
}

func TestConvertBusinessFailureWithoutData(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":30001}`)); err == nil ||
		err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != 30001 {
		t.Fatalf("30001 应 business: %v", err)
	}
}

func TestConvertMalformedSuccessDataIsNotAnEmptyPage(t *testing.T) {
	// 对齐 user_history.rs:247-260：data=null、songs 非数组、null 行元素都失败。
	for _, payload := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":{"songs":"invalid"}}`,
		`{"status":1,"error_code":0,"data":{"songs":[{"mxid":123},null]}}`,
		`{"status":1,"error_code":0,"data":{"songs":5}}`,
		// 信封缺 status/error_code 键也是 decode（上游 serde 必填字段）。
		`{"status":1}`,
		`{"error_code":0,"data":{}}`,
	} {
		if _, err := Convert([]byte(payload)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", payload, err)
		}
	}
}

func TestConvertAbsentOrEmptySongListsKeepPagination(t *testing.T) {
	cases := []string{
		`{"status":1,"error_code":0,"data":{"has_more":1,"bp":"next"}}`,
		`{"status":1,"error_code":0,"data":{"has_more":1,"bp":"next","songs":{}}}`,
		`{"status":1,"error_code":0,"data":{"has_more":1,"bp":"next","songs":null}}`,
	}
	for _, payload := range cases {
		page, apiErr := Convert([]byte(payload))
		if apiErr != nil {
			t.Fatalf("%s: %v", payload, apiErr)
		}
		if len(page.Items) != 0 {
			t.Fatalf("%s: items=%d", payload, len(page.Items))
		}
		if page.HasMore == nil || !*page.HasMore || page.Cursor == nil || *page.Cursor != "next" {
			t.Fatalf("%s: page=%+v", payload, page)
		}
	}
}

func TestConvertUnknownFactsStayNull(t *testing.T) {
	// 对齐 user_history.rs:283-307：坏 has_more/pc 落 nil，不抹掉行或游标。
	payload := `{"status":1,"error_code":0,"data":{"bp":"next","has_more":99,"songs":[{"mxid":123,"pc":"unknown"}]}}`
	page, apiErr := Convert([]byte(payload))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if page.Cursor == nil || *page.Cursor != "next" || page.HasMore != nil || page.Finished != nil {
		t.Fatalf("page=%+v", page)
	}
	if len(page.Items) != 1 || page.Items[0].SongID != "123" || page.Items[0].PlayCount != nil {
		t.Fatalf("items=%+v", page.Items)
	}
	encoded, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(encoded, &value); err != nil {
		t.Fatal(err)
	}
	if value["has_more"] != nil || value["finished"] != nil {
		t.Fatalf("未知分页事实应为 null: %v", value)
	}
	items := value["items"].([]any)
	if items[0].(map[string]any)["play_count"] != nil {
		t.Fatalf("未知 play_count 应为 null: %v", items[0])
	}
}

func TestConvertExplicitZeroPreserved(t *testing.T) {
	page, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"has_more":0,"songs":[{"mxid":123,"pc":0}]}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if page.HasMore == nil || *page.HasMore || page.Finished == nil || !*page.Finished {
		t.Fatalf("page=%+v", page)
	}
	if page.Items[0].PlayCount == nil || *page.Items[0].PlayCount != 0 {
		t.Fatalf("play_count=%v", page.Items[0].PlayCount)
	}
}

func TestConvertBusinessErrorsTakePriorityOverBadData(t *testing.T) {
	for _, tc := range []struct {
		code int64
		kind string
	}{{20017, apierr.KindAuthentication}, {30001, apierr.KindBusiness}} {
		payload, err := json.Marshal(map[string]any{
			"status": 0, "error_code": tc.code, "data": map[string]any{"songs": "invalid"},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, apiErr := Convert(payload)
		if apiErr == nil || apiErr.Kind != tc.kind || apiErr.Code == nil || *apiErr.Code != tc.code {
			t.Fatalf("code=%d 应 %s: %v", tc.code, tc.kind, apiErr)
		}
	}
}

func TestConvertBitrateOverflowIsNil(t *testing.T) {
	page, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"songs":[{"mxid":1,"info":{"bitrate":4294967296}}]}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if page.Items[0].Bitrate != nil {
		t.Fatalf("越界 bitrate 应 nil: %v", *page.Items[0].Bitrate)
	}
}
