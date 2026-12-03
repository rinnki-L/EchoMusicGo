package store

import (
	"fmt"
	"testing"

	"probe/domain"
)

func benchSongs(n int) []domain.SongSummary {
	songs := make([]domain.SongSummary, 0, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%d", i)
		songs = append(songs, domain.SongSummary{
			ID: id, Hash: "hash-" + id, Title: "歌曲 " + id,
			Artists: []domain.ArtistRef{{Name: "歌手"}}, AlbumID: "album",
			CoverURL: "https://img/" + id,
		})
	}
	return songs
}

// SQLite 批量写入是资料库的主要负载；基准覆盖事务内 200 首 upsert。
func BenchmarkUpsertSongs200(b *testing.B) {
	lib, err := OpenLibrary(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer lib.Close()
	songs := benchSongs(200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := lib.UpsertSongs(songs); err != nil {
			b.Fatal(err)
		}
	}
}
