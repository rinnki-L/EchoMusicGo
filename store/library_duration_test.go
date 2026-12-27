package store

import (
	"errors"
	"testing"
	"time"

	"probe/domain"
)

// statsSong 造一条带歌手/专辑元数据的歌曲，供统计聚合与时长测试共用。
func statsSong(id, title, artist, albumID, albumTitle string) domain.SongSummary {
	at := albumTitle
	return domain.SongSummary{
		ID:         id,
		Hash:       "hash-" + id,
		Title:      title,
		Artists:    []domain.ArtistRef{{Name: artist}},
		AlbumID:    albumID,
		AlbumTitle: &at,
		CoverURL:   "http://img/" + id,
	}
}

func TestSchemaV2AddsListenedMS(t *testing.T) {
	lib := openTempLibrary(t)
	var version int
	if err := lib.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	// 集成后库版本已到 v3（v2 加 listened_ms，v3 建歌词表）；这里仍验证
	// 本特性：v2 之后 listened_ms 列存在且默认 0。
	if version != librarySchemaVersion {
		t.Fatalf("user_version=%d, want %d", version, librarySchemaVersion)
	}
	// listened_ms 列应存在：写一行后能读回默认 0。
	if err := lib.RecordPlay("x", time.Now(), "playback"); err != nil {
		t.Fatal(err)
	}
	var ms int64
	if err := lib.db.QueryRow(`SELECT listened_ms FROM play_history WHERE song_id = 'x'`).Scan(&ms); err != nil {
		t.Fatalf("listened_ms 列不可读: %v", err)
	}
	if ms != 0 {
		t.Fatalf("新行 listened_ms 默认应为 0, 实际 %d", ms)
	}
}

func TestAddPlayedDurationSumsIntoLatestRow(t *testing.T) {
	lib := openTempLibrary(t)
	if err := lib.UpsertSongs([]domain.SongSummary{statsSong("s1", "甲", "A", "al", "专辑")}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := lib.RecordPlay("s1", now, "playback"); err != nil {
		t.Fatal(err)
	}
	if err := lib.RecordPlay("s1", now.Add(time.Second), "playback"); err != nil {
		t.Fatal(err)
	}
	// 两次累加都记到最近一行。
	if err := lib.AddPlayedDuration("s1", 5000); err != nil {
		t.Fatal(err)
	}
	if err := lib.AddPlayedDuration("s1", 3000); err != nil {
		t.Fatal(err)
	}
	// 负数/零忽略。
	if err := lib.AddPlayedDuration("s1", -100); err != nil {
		t.Fatal(err)
	}
	// 空 ID 报错。
	if err := lib.AddPlayedDuration("", 100); err == nil {
		t.Fatal("空 song id 应报错")
	}

	var latest, first int64
	if err := lib.db.QueryRow(
		`SELECT listened_ms FROM play_history WHERE song_id='s1' ORDER BY id DESC LIMIT 1`).Scan(&latest); err != nil {
		t.Fatal(err)
	}
	if err := lib.db.QueryRow(
		`SELECT listened_ms FROM play_history WHERE song_id='s1' ORDER BY id ASC LIMIT 1`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if latest != 8000 {
		t.Fatalf("最近一行 listened_ms=%d, want 8000", latest)
	}
	if first != 0 {
		t.Fatalf("更早一行不应被更新, listened_ms=%d", first)
	}
}

func TestAddPlayedDurationNilGuard(t *testing.T) {
	var lib *Library
	if err := lib.AddPlayedDuration("s1", 1000); !errors.Is(err, errNilStore) {
		t.Fatalf("零值 Library.AddPlayedDuration 应返回 errNilStore，得到 %v", err)
	}
}
