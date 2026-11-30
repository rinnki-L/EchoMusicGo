package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"probe/domain"
)

func openTempLibrary(t *testing.T) *Library {
	t.Helper()
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	return lib
}

func song(id, title string) domain.SongSummary {
	return domain.SongSummary{
		ID:       id,
		Hash:     "hash-" + id,
		Title:    title,
		Artists:  []domain.ArtistRef{{Name: "歌手"}},
		AlbumID:  "album",
		CoverURL: "http://img/" + id,
	}
}

func countRows(t *testing.T, lib *Library, query string, args ...any) int {
	t.Helper()
	var n int
	if err := lib.db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOpenLibraryMigrationIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	lib, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	if err := lib.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != librarySchemaVersion {
		t.Fatalf("user_version=%d, want %d", version, librarySchemaVersion)
	}
	// DSN 里的 PRAGMA 必须真正生效。
	var journal string
	if err := lib.db.QueryRow(`PRAGMA journal_mode`).Scan(&journal); err != nil {
		t.Fatal(err)
	}
	if journal != "wal" {
		t.Fatalf("journal_mode=%q, want wal", journal)
	}
	var foreignKeys int
	if err := lib.db.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys=%d, want 1", foreignKeys)
	}
	var busyTimeout int
	if err := lib.db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatal(err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("busy_timeout=%d, want 5000", busyTimeout)
	}
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}

	// 第二次打开不得重复执行迁移（表已存在会报错，这里主要确认不报错且版本不变）。
	again, err := OpenLibrary(dir)
	if err != nil {
		t.Fatalf("重复打开失败: %v", err)
	}
	defer again.Close()
	if err := again.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != librarySchemaVersion {
		t.Fatalf("重复打开后 user_version=%d", version)
	}
	// 表仍然可用。
	if err := again.UpsertSongs([]domain.SongSummary{song("1", "歌")}); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 无 POSIX 权限语义")
	}
	dir := t.TempDir()
	lib, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	info, err := os.Stat(filepath.Join(dir, LibraryFileName))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("库文件权限 = %o, want 600", perm)
	}
}

func TestOpenLibraryErrorDoesNotLeakPath(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenLibrary(blocker)
	if err == nil {
		t.Fatal("把文件当目录应失败")
	}
	if strings.Contains(err.Error(), dir) || strings.Contains(err.Error(), "not-a-dir") {
		t.Fatalf("错误文案泄漏路径: %v", err)
	}
}

func TestUpsertSongsDeduplicates(t *testing.T) {
	lib := openTempLibrary(t)
	if err := lib.UpsertSongs([]domain.SongSummary{song("1", "旧标题"), song("2", "另一首")}); err != nil {
		t.Fatal(err)
	}
	if err := lib.UpsertSongs([]domain.SongSummary{song("1", "新标题")}); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, lib, `SELECT COUNT(*) FROM songs`); n != 2 {
		t.Fatalf("songs=%d, want 2", n)
	}
	var title string
	if err := lib.db.QueryRow(`SELECT title FROM songs WHERE id='1'`).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "新标题" {
		t.Fatalf("upsert 未更新标题: %q", title)
	}
	// 缺少 id 的行跳过而非让整批失败。
	if err := lib.UpsertSongs([]domain.SongSummary{{Title: "无 ID"}}); err != nil {
		t.Fatalf("缺 id 的行不应让整批失败: %v", err)
	}
}

func TestReplacePlaylistTracksKeepsOrderAndDedupes(t *testing.T) {
	lib := openTempLibrary(t)
	if err := lib.ReplacePlaylistTracks("7", []domain.SongSummary{song("a", "A"), song("b", "B"), song("a", "A")}); err != nil {
		t.Fatal(err)
	}
	got, err := lib.PlaylistTracks("7")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("重复 song id 应只有一行，实际 %d 行", len(got))
	}
	if got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("顺序不符: %+v", got)
	}
	if got[0].Title != "A" || len(got[0].Artists) != 1 || got[0].Artists[0].Name != "歌手" {
		t.Fatalf("歌曲字段往返不符: %+v", got[0])
	}

	// 整体替换后旧的曲目不残留。
	if err := lib.ReplacePlaylistTracks("7", []domain.SongSummary{song("c", "C")}); err != nil {
		t.Fatal(err)
	}
	got, err = lib.PlaylistTracks("7")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "c" {
		t.Fatalf("替换后曲目不符: %+v", got)
	}
}

func TestReplacePlaylistTracksIsAtomic(t *testing.T) {
	lib := openTempLibrary(t)
	if err := lib.ReplacePlaylistTracks("9", []domain.SongSummary{song("old1", "旧1"), song("old2", "旧2")}); err != nil {
		t.Fatal(err)
	}
	// 用触发器在第二步插入时失败，验证先删后插整体回滚。
	if _, err := lib.db.Exec(`CREATE TRIGGER fail_boom BEFORE INSERT ON playlist_tracks
		WHEN NEW.song_id = 'boom' BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	err := lib.ReplacePlaylistTracks("9", []domain.SongSummary{song("new", "新"), song("boom", "炸")})
	if err == nil {
		t.Fatal("触发失败时应返回错误")
	}
	got, listErr := lib.PlaylistTracks("9")
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(got) != 2 || got[0].ID != "old1" || got[1].ID != "old2" {
		t.Fatalf("失败后应保留旧曲目，实际: %+v", got)
	}
	// 新插入的歌曲元数据也随事务回滚。
	if n := countRows(t, lib, `SELECT COUNT(*) FROM songs WHERE id IN ('new','boom')`); n != 0 {
		t.Fatalf("失败事务的歌曲残留 %d 行", n)
	}
}

func TestRecordPlayAndRecentPlaysOrder(t *testing.T) {
	lib := openTempLibrary(t)
	base := time.Unix(1_700_000_000, 0)
	for i, id := range []string{"a", "b", "c"} {
		if err := lib.RecordPlay(id, base.Add(time.Duration(i)*time.Second), "queue"); err != nil {
			t.Fatal(err)
		}
	}
	got, err := lib.RecentPlays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("history=%d", len(got))
	}
	if got[0].SongID != "c" || got[2].SongID != "a" {
		t.Fatalf("历史未按时间倒序: %+v", got)
	}
	if got[0].Source != "queue" || !got[0].PlayedAt.Equal(base.Add(2*time.Second)) {
		t.Fatalf("历史字段不符: %+v", got[0])
	}
	if err := lib.RecordPlay("", time.Time{}, "x"); err == nil {
		t.Fatal("空 song id 应报错")
	}
}

func TestLibraryConcurrentReadWriteUnderWAL(t *testing.T) {
	lib := openTempLibrary(t)
	if err := lib.ReplacePlaylistTracks("1", []domain.SongSummary{song("s1", "S1")}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				if err := lib.RecordPlay(fmt.Sprintf("w%d-%d", w, i), time.Now(), "test"); err != nil {
					errs <- err
					return
				}
			}
		}(w)
	}
	for r := 0; r < 8; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				if _, err := lib.PlaylistTracks("1"); err != nil {
					errs <- err
					return
				}
				if _, err := lib.RecentPlays(10); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("WAL 并发读写失败: %v", err)
	}
	if n := countRows(t, lib, `SELECT COUNT(*) FROM play_history`); n != 80 {
		t.Fatalf("history=%d, want 80", n)
	}
}

func TestLibraryNilGuard(t *testing.T) {
	var lib *Library
	if err := lib.UpsertSongs(nil); !errors.Is(err, errNilStore) {
		t.Fatalf("零值 Library 应返回 errNilStore，得到 %v", err)
	}
	if _, err := lib.PlaylistTracks("1"); !errors.Is(err, errNilStore) {
		t.Fatalf("零值 Library 应返回 errNilStore，得到 %v", err)
	}
}
