package domain

import (
	"encoding/json"
	"testing"
)

// 防的回归：DTO 的 UnmarshalJSON 入口绕过 jsonutil，导致数字字符串 id 丢失。
func TestDTOUnmarshalEntryPoints(t *testing.T) {
	var ref ArtistRef
	if err := json.Unmarshal([]byte(`{"id":"7","name":"歌手"}`), &ref); err != nil {
		t.Fatal(err)
	}
	if ref.ID == nil || *ref.ID != 7 || ref.Name != "歌手" {
		t.Fatalf("ArtistRef=%+v", ref)
	}

	var song SearchSong
	raw := `{"audio_id":"9","id":"song-1","hash":"h","title":"歌","artists":[{"id":1,"name":"a"}],"metadata":{"bpm":"120"},"original":"1"}`
	if err := json.Unmarshal([]byte(raw), &song); err != nil {
		t.Fatal(err)
	}
	if song.AudioID == nil || *song.AudioID != 9 || song.ID != "song-1" || song.Title != "歌" ||
		len(song.Artists) != 1 || song.Original == nil || !*song.Original {
		t.Fatalf("SearchSong=%+v", song)
	}
}
