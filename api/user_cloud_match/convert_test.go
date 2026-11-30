package user_cloud_match

import (
	"encoding/json"
	"testing"

	"probe/apierr"
)

func TestConvertKnownNestedGroups(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[[{
		"album_audio_id":38232532,"audio_id":978806,
		"author_name":"歌手","songname":"歌曲",
		"audio_info":{"hash":"AHASH","bitrate":320},
		"authors":[{"author_id":9}],"foo":"bar"}]]}`)
	result, apiErr := convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Matches) != 1 {
		t.Fatalf("matches=%d", len(result.Matches))
	}
	m := result.Matches[0]
	if m.AudioID == nil || *m.AudioID != 978806 || m.AlbumAudioID == nil || *m.AlbumAudioID != 38232532 {
		t.Fatalf("ids=%v/%v", m.AudioID, m.AlbumAudioID)
	}
	if m.AuthorName != "歌手" || m.Songname != "歌曲" {
		t.Fatalf("text=%q/%q", m.AuthorName, m.Songname)
	}
	if m.AudioInfo == nil || m.AudioInfo.Hash != "AHASH" {
		t.Fatalf("audio_info=%+v", m.AudioInfo)
	}
	if _, ok := m.AudioInfo.Extensions["bitrate"]; !ok {
		t.Fatalf("audio extensions=%v", m.AudioInfo.Extensions)
	}
	if _, ok := m.Extensions["authors"]; !ok {
		t.Fatalf("match extensions=%v", m.Extensions)
	}
	if len(result.Extensions) != 0 {
		t.Fatalf("extensions=%v", result.Extensions)
	}
}

func TestConvertUnknownSingleObject(t *testing.T) {
	// 未知 hash：单个空对象 → matches 空，extensions 含该对象。
	result, apiErr := convert([]byte(`{"status":1,"error_code":0,"data":[{}]}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Matches) != 0 {
		t.Fatalf("matches=%d", len(result.Matches))
	}
	if len(result.Extensions) != 1 {
		t.Fatalf("extensions=%v", result.Extensions)
	}
	obj, ok := result.Extensions[0].(map[string]any)
	if !ok || len(obj) != 0 {
		t.Fatalf("extension=%v", result.Extensions[0])
	}
}

func TestConvertSingleValueAndNull(t *testing.T) {
	// data 非数组 → 包成单元素（此处为对象 → 进 extensions）。
	result, apiErr := convert([]byte(`{"status":1,"error_code":0,"data":{"k":"v"}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Matches) != 0 || len(result.Extensions) != 1 {
		t.Fatalf("matches/ext=%v/%v", result.Matches, result.Extensions)
	}
	// data 缺失/null → 单元素 null → extensions [nil]。
	result, apiErr = convert([]byte(`{"status":1,"error_code":0,"data":null}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Matches) != 0 || len(result.Extensions) != 1 || result.Extensions[0] != nil {
		t.Fatalf("null: matches/ext=%v/%v", result.Matches, result.Extensions)
	}
}

func TestConvertErrors(t *testing.T) {
	_, apiErr := convert([]byte(`{"status":0,"error_code":20017}`))
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("应 authentication: %v", apiErr)
	}
	_, apiErr = convert([]byte(`{"status":0,"error_code":20001,"msg":"x"}`))
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 20001 {
		t.Fatalf("应 business: %v", apiErr)
	}
}

func TestMatchMarshalFlattensExtensions(t *testing.T) {
	id := uint64(5)
	m := Match{AudioID: &id, AuthorName: "a", Extensions: map[string]any{"authors": []any{"x"}}}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(b, &obj); err != nil {
		t.Fatal(err)
	}
	if _, ok := obj["authors"]; !ok {
		t.Fatalf("flatten 未生效: %s", b)
	}
	if _, ok := obj["audio_id"]; !ok {
		t.Fatalf("缺少 audio_id: %s", b)
	}
	if _, ok := obj["extensions"]; ok {
		t.Fatalf("不应序列化 extensions 键: %s", b)
	}
}
