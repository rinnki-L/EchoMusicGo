package user_cloud_match

import (
	"encoding/json"
	"testing"

	"probe/apierr"
)

func TestConvertKnownNestedGroups(t *testing.T) {
	raw := []byte(`{
		"status":1,"error_code":0,
		"data":[[{
			"album_audio_id":38232532,
			"audio_id":978806,
			"author_name":"歌手",
			"songname":"歌名",
			"audio_info":{"hash":"AbCdEf0123456789abcdef0123456789","duration":231000,"bitrate":4},
			"authors":[{"name":"歌手"}],
			"rel_album_info":{"album_id":1}
		}]]
	}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got.Matches) != 1 || len(got.Extensions) != 0 {
		t.Fatalf("matches=%d extensions=%d", len(got.Matches), len(got.Extensions))
	}
	m := got.Matches[0]
	if m.AudioID == nil || *m.AudioID != 978806 || m.AlbumAudioID == nil || *m.AlbumAudioID != 38232532 {
		t.Fatalf("ids=%+v", m)
	}
	if m.AuthorName != "歌手" || m.Songname != "歌名" {
		t.Fatalf("text=%+v", m)
	}
	if m.AudioInfo == nil || m.AudioInfo.Hash != "AbCdEf0123456789abcdef0123456789" {
		t.Fatalf("audio=%+v", m.AudioInfo)
	}
	if m.AudioInfo.Extensions["duration"] == nil || m.AudioInfo.Extensions["bitrate"] == nil {
		t.Fatalf("audio extensions=%+v", m.AudioInfo.Extensions)
	}
	if m.Extensions["authors"] == nil || m.Extensions["rel_album_info"] == nil {
		t.Fatalf("match extensions=%+v", m.Extensions)
	}
}

func TestConvertUnknownHashSingleEmptyObject(t *testing.T) {
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got.Matches) != 0 || len(got.Extensions) != 1 {
		t.Fatalf("matches=%d extensions=%v", len(got.Matches), got.Extensions)
	}
	if obj, ok := got.Extensions[0].(map[string]any); !ok || len(obj) != 0 {
		t.Fatalf("extension=%#v", got.Extensions[0])
	}
}

func TestConvertMixedGroupsAndTolerantFields(t *testing.T) {
	raw := []byte(`{
		"status":1,"error_code":0,
		"data":[
			"unmapped",
			[{"album_audio_id":"123","audio_id":null,"author_name":5,"songname":[],"audio_info":[]}],
			[{"audio_info":{"hash":123}}]
		]
	}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got.Matches) != 2 || len(got.Extensions) != 1 || got.Extensions[0] != "unmapped" {
		t.Fatalf("matches=%d extensions=%v", len(got.Matches), got.Extensions)
	}
	if got.Matches[0].AlbumAudioID == nil || *got.Matches[0].AlbumAudioID != 123 {
		t.Fatalf("string id: %+v", got.Matches[0])
	}
	if got.Matches[0].AudioID != nil {
		t.Fatalf("null audio_id should be nil: %+v", got.Matches[0].AudioID)
	}
	if got.Matches[0].AuthorName != "5" || got.Matches[0].Songname != "" {
		t.Fatalf("text tolerance: %+v", got.Matches[0])
	}
	if got.Matches[0].AudioInfo != nil {
		t.Fatalf("non-object audio_info should be nil: %+v", got.Matches[0].AudioInfo)
	}
	if got.Matches[1].AudioInfo == nil || got.Matches[1].AudioInfo.Hash != "123" {
		t.Fatalf("numeric hash text: %+v", got.Matches[1].AudioInfo)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, apiErr := Convert([]byte(`{"status":0,"error_code":20017}`)); apiErr == nil || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("20017 should be authentication: %+v", apiErr)
	}
	if _, apiErr := Convert([]byte(`{"status":0,"error_code":20018}`)); apiErr == nil ||
		apiErr.Kind != apierr.KindAuthentication || apiErr.Code == nil || *apiErr.Code != 20018 {
		t.Fatalf("20018 should keep authentication: %+v", apiErr)
	}
	if _, apiErr := Convert([]byte(`{"msg":"用户登录已过期，请重新登录"}`)); apiErr == nil || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("expired message should be authentication: %+v", apiErr)
	}
	if _, apiErr := Convert([]byte(`{"status":0,"error_code":20010}`)); apiErr == nil || apiErr.Kind != apierr.KindBusiness {
		t.Fatalf("business error: %+v", apiErr)
	}
	if _, apiErr := Convert([]byte(`not json`)); apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("bad json: %+v", apiErr)
	}
	if _, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":[[1]]}`)); apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("non-object row: %+v", apiErr)
	}
	if _, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":[[{"album_audio_id":18446744073709551616}]]}`)); apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("overflow should fail decode: %+v", apiErr)
	}
}

func TestConvertMissingDataKeepsOneExtension(t *testing.T) {
	got, apiErr := Convert([]byte(`{"status":1,"error_code":0}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got.Matches) != 0 || len(got.Extensions) != 1 || got.Extensions[0] != nil {
		t.Fatalf("missing data: matches=%d extensions=%#v", len(got.Matches), got.Extensions)
	}
}

func TestMarshalFlattensExtensions(t *testing.T) {
	audioID := uint64(978806)
	albumID := uint64(38232532)
	raw := []byte(`{"status":1,"error_code":0,"data":[[{"audio_id":978806,"album_audio_id":38232532,"author_name":"Singer","songname":"Song","audio_info":{"hash":"abcdef0123456789abcdef0123456789","duration":1},"authors":[]}]]}`)
	got, apiErr := Convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	got.Matches[0].AudioID = &audioID
	got.Matches[0].AlbumAudioID = &albumID
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var obj struct {
		Matches []map[string]any `json:"matches"`
	}
	if err := json.Unmarshal(encoded, &obj); err != nil {
		t.Fatal(err)
	}
	m := obj.Matches[0]
	if m["audio_info"].(map[string]any)["duration"].(float64) != 1 {
		t.Fatalf("audio extensions not flattened: %#v", m["audio_info"])
	}
	if _, ok := m["authors"]; !ok {
		t.Fatalf("match extensions not flattened: %#v", m)
	}
	if _, ok := m["Extensions"]; ok {
		t.Fatalf("extensions must not be nested: %#v", m)
	}
}
