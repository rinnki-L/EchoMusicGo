package listentogetherkit

import (
	"encoding/json"
	"testing"

	"probe/domain/jsonutil"
)

const sampleSongJSON = `{
  "hash":"TOPHASH",
  "album_audio_id":"",
  "song_name":"Woodland Caribou",
  "mixsongid":"878751506",
  "singername":"Panopticon",
  "duration":730,
  "album_info":{"album_id":"189879325","album_name":"Det hjemsøkte hjertet","sizable_cover":"https://x/{size}.jpg","publish_date":"2024-01-01","is_publish":1,"hidden":"keep"},
  "authors":[{"author_id":229704,"author_name":"Panopticon","sizable_avatar":"","is_publish":1}],
  "canplay":1,"genting":1,"genting_source":1,"anchor_play":1,"buy_type":0,
  "genting_hash":"GH","genting_album_audio_id":"GID",
  "user_info":[{"userid":"900001","nick_name":"me","user_pic":"","room_extra_field":7}],
  "hash_high":"BE7EE1E176472C1B62A57EA8DA0C6612","filesize_high":154495617,"privilege_high":10,
  "privilege_128":10,
  "trans_param":{"language":"英语","cid":595641789,"cpy_grade":5,"cpy_map":"2","unknown_key":"keep"}
}`

func TestSongConversion(t *testing.T) {
	parsed, perr := jsonutil.Parse([]byte(sampleSongJSON))
	if perr != nil {
		t.Fatal(perr)
	}
	raw, _ := parsed.(map[string]any)
	rs, err := Song(raw)
	if err != nil {
		t.Fatal(err)
	}
	if rs.Song.ID != "878751506" {
		t.Fatalf("id=%q", rs.Song.ID)
	}
	if rs.Song.Title != "Woodland Caribou" {
		t.Fatalf("title=%q", rs.Song.Title)
	}
	if rs.Song.DurationMS == nil || *rs.Song.DurationMS != 730000 {
		t.Fatalf("duration=%v", rs.Song.DurationMS)
	}
	if rs.Song.AlbumID != "189879325" || rs.Song.AlbumTitle == nil || *rs.Song.AlbumTitle != "Det hjemsøkte hjertet" {
		t.Fatalf("album=%q %v", rs.Song.AlbumID, rs.Song.AlbumTitle)
	}
	if len(rs.Song.Artists) != 1 || rs.Song.Artists[0].ID == nil || *rs.Song.Artists[0].ID != 229704 {
		t.Fatalf("artists=%+v", rs.Song.Artists)
	}
	if rs.Song.Metadata.Language == nil || *rs.Song.Metadata.Language != "英语" {
		t.Fatalf("language=%v", rs.Song.Metadata.Language)
	}
	if rs.Song.Metadata.Rights.CopyrightGrade == nil || *rs.Song.Metadata.Rights.CopyrightGrade != 5 {
		t.Fatalf("rights grade=%v", rs.Song.Metadata.Rights.CopyrightGrade)
	}
	// 128 档权益被房间字段覆盖，且时长对齐歌曲时长。
	var found128, foundHigh bool
	for _, r := range rs.Song.Metadata.Resources {
		switch r.Quality {
		case "128":
			found128 = true
			if r.Privilege == nil || *r.Privilege != 10 {
				t.Fatalf("128 privilege=%v", r.Privilege)
			}
			if r.DurationMS == nil || *r.DurationMS != 730000 {
				t.Fatalf("128 duration=%v", r.DurationMS)
			}
		case "high":
			foundHigh = true
			if r.Hash == nil || *r.Hash != "BE7EE1E176472C1B62A57EA8DA0C6612" {
				t.Fatalf("high hash=%v", r.Hash)
			}
			if r.SizeBytes == nil || *r.SizeBytes != 154495617 {
				t.Fatalf("high size=%v", r.SizeBytes)
			}
			if r.Privilege == nil || *r.Privilege != 10 {
				t.Fatalf("high privilege=%v", r.Privilege)
			}
		}
	}
	if !found128 || !foundHigh {
		t.Fatalf("resources 缺 128/high: %+v", rs.Song.Metadata.Resources)
	}
	if rs.Room.CanPlayCode == nil || *rs.Room.CanPlayCode != 1 || rs.Room.GentingCode == nil || *rs.Room.GentingCode != 1 {
		t.Fatalf("room facts=%+v", rs.Room)
	}
	if rs.Room.OriginalHash != "GH" || rs.Room.OriginalSongID != "GID" {
		t.Fatalf("original=%q/%q", rs.Room.OriginalHash, rs.Room.OriginalSongID)
	}
	if len(rs.Room.AddedBy) != 1 || rs.Room.AddedBy[0].ID != "900001" {
		t.Fatalf("addedBy=%+v", rs.Room.AddedBy)
	}
	// provider_extension 保留未映射键。
	var ext map[string]any
	if err := json.Unmarshal(rs.Song.Metadata.ProviderExtension, &ext); err != nil {
		t.Fatal(err)
	}
	roomTrans, _ := ext["room_trans"].(map[string]any)
	if roomTrans["cid"] != float64(595641789) || roomTrans["unknown_key"] != "keep" {
		t.Fatalf("room_trans=%v", roomTrans)
	}
	if _, ok := roomTrans["language"]; ok {
		t.Fatal("language 应已被消费，不在 room_trans")
	}
	roomExtra, _ := ext["room_extra"].(map[string]any)
	if len(roomExtra) != 0 {
		t.Fatalf("room_extra 应无剩余键: %v", roomExtra)
	}
	roomAlbum, _ := ext["room_album"].(map[string]any)
	if pc, ok := roomAlbum["publication_code"].(float64); !ok || pc != 1 {
		t.Fatalf("room_album pc=%v", roomAlbum["publication_code"])
	}
	albumExt, _ := roomAlbum["extension"].(map[string]any)
	if albumExt["hidden"] != "keep" {
		t.Fatalf("album extension=%v", albumExt)
	}
}

func TestSongEmptyFallsBackToOriginal(t *testing.T) {
	parsed, _ := jsonutil.Parse([]byte(`{"hash":"H","mixsongid":"M","singername":"X"}`))
	raw, _ := parsed.(map[string]any)
	rs, err := Song(raw)
	if err != nil {
		t.Fatal(err)
	}
	if rs.Room.OriginalHash != "H" || rs.Room.OriginalSongID != "M" {
		t.Fatalf("fallback original=%q/%q", rs.Room.OriginalHash, rs.Room.OriginalSongID)
	}
	if len(rs.Song.Artists) != 1 || rs.Song.Artists[0].Name != "X" {
		t.Fatalf("singername fallback=%+v", rs.Song.Artists)
	}
}

func TestProfileConversion(t *testing.T) {
	p := Profile(map[string]any{
		"userid": "42", "nick_name": "n", "user_pic": "https://a/{size}.jpg",
		"enter_time": 10, "enter_duration": 0, "extra": true,
	})
	if p.ID != "42" || p.Name != "n" || p.AvatarURL == nil || *p.AvatarURL != "https://a/240.jpg" {
		t.Fatalf("profile=%+v", p)
	}
	if p.EnteredAtSeconds == nil || *p.EnteredAtSeconds != 10 || p.EnteredDurationSec == nil || *p.EnteredDurationSec != 0 {
		t.Fatalf("times=%+v", p)
	}
	if p.Extension["extra"] != true {
		t.Fatalf("extension=%v", p.Extension)
	}
}
