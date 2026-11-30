package services

import (
	"testing"
	"time"

	"probe/domain"
)

// summaryOf 造一条带 id/title 的元数据，便于断言回查结果。
func summaryOf(id, title string) domain.SongSummary {
	return domain.SongSummary{
		ID:       id,
		Hash:     "hash-" + id,
		Title:    title,
		Artists:  []domain.ArtistRef{{Name: "歌手"}},
		CoverURL: "http://img/" + id,
	}
}

func TestHistoryRecentPlaysJoinsMetadata(t *testing.T) {
	lib := openLibrary(t)
	if err := lib.UpsertSongs([]domain.SongSummary{summaryOf("a", "甲"), summaryOf("b", "乙")}); err != nil {
		t.Fatal(err)
	}
	base := time.Unix(1_700_000_000, 0)
	if err := lib.RecordPlay("a", base, "playback"); err != nil {
		t.Fatal(err)
	}
	if err := lib.RecordPlay("b", base.Add(time.Minute), "playback"); err != nil {
		t.Fatal(err)
	}

	s := NewHistory(lib)
	got, err := s.RecentPlays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("entries=%d, want 2", len(got))
	}
	// 时间倒序：b 在前。
	if got[0].Song.ID != "b" || got[1].Song.ID != "a" {
		t.Fatalf("顺序不符: %+v", got)
	}
	if !got[0].HasMetadata || got[0].Song.Title != "乙" || got[0].Song.CoverURL != "http://img/b" {
		t.Fatalf("元数据未关联: %+v", got[0])
	}
	if !got[0].PlayedAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("播放时间不符: %v", got[0].PlayedAt)
	}
}

func TestHistoryDedupesBySongIDKeepingLatest(t *testing.T) {
	lib := openLibrary(t)
	if err := lib.UpsertSongs([]domain.SongSummary{summaryOf("a", "甲"), summaryOf("b", "乙")}); err != nil {
		t.Fatal(err)
	}
	base := time.Unix(1_700_000_000, 0)
	// 顺序：a(0s) → b(1s) → a(2s)，去重后应只剩 a(2s)、b(1s)。
	for _, p := range []struct {
		id string
		at time.Time
	}{
		{"a", base},
		{"b", base.Add(time.Second)},
		{"a", base.Add(2 * time.Second)},
	} {
		if err := lib.RecordPlay(p.id, p.at, "playback"); err != nil {
			t.Fatal(err)
		}
	}

	s := NewHistory(lib)
	got, err := s.RecentPlays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("去重后 entries=%d, want 2: %+v", len(got), got)
	}
	if got[0].Song.ID != "a" || got[1].Song.ID != "b" {
		t.Fatalf("去重顺序不符: %+v", got)
	}
	// a 保留的是最近一次（2s）。
	if !got[0].PlayedAt.Equal(base.Add(2 * time.Second)) {
		t.Fatalf("a 应保留最近一次播放时间: %v", got[0].PlayedAt)
	}
}

func TestHistoryMissingMetadataIsPlaceholder(t *testing.T) {
	lib := openLibrary(t)
	// 只为 a 缓存元数据；b 没有（模拟老的播放记录）。
	if err := lib.UpsertSongs([]domain.SongSummary{summaryOf("a", "甲")}); err != nil {
		t.Fatal(err)
	}
	base := time.Unix(1_700_000_000, 0)
	if err := lib.RecordPlay("a", base, "playback"); err != nil {
		t.Fatal(err)
	}
	if err := lib.RecordPlay("b", base.Add(time.Second), "playback"); err != nil {
		t.Fatal(err)
	}

	s := NewHistory(lib)
	got, err := s.RecentPlays(10)
	if err != nil {
		t.Fatalf("元数据缺失不应让整页失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("entries=%d, want 2", len(got))
	}
	// b 在前，占位：只填 ID，HasMetadata=false。
	if got[0].Song.ID != "b" || got[0].HasMetadata {
		t.Fatalf("缺失元数据应保留为占位: %+v", got[0])
	}
	if got[0].Song.Title != "" {
		t.Fatalf("占位条目的标题应为空，交给界面填占位: %q", got[0].Song.Title)
	}
	if !got[1].HasMetadata || got[1].Song.Title != "甲" {
		t.Fatalf("有元数据的条目应正常关联: %+v", got[1])
	}
}

func TestHistoryEmptyLibrary(t *testing.T) {
	lib := openLibrary(t)
	s := NewHistory(lib)
	got, err := s.RecentPlays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("空库应返回空，实际 %d", len(got))
	}
}

func TestHistoryLimitBoundaries(t *testing.T) {
	lib := openLibrary(t)
	base := time.Unix(1_700_000_000, 0)
	songs := make([]domain.SongSummary, 0, 6)
	for i, id := range []string{"a", "b", "c", "d", "e", "f"} {
		songs = append(songs, summaryOf(id, id))
		if err := lib.RecordPlay(id, base.Add(time.Duration(i)*time.Second), "playback"); err != nil {
			t.Fatal(err)
		}
	}
	if err := lib.UpsertSongs(songs); err != nil {
		t.Fatal(err)
	}

	s := NewHistory(lib)
	// 小 limit：只取最新 2 条。
	got, err := s.RecentPlays(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Song.ID != "f" || got[1].Song.ID != "e" {
		t.Fatalf("limit=2 不符: %+v", got)
	}

	// limit<=0 走 store 默认（50），应拿到全部 6 条。
	got, err = s.RecentPlays(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 6 {
		t.Fatalf("limit<=0 应取默认并返回全部 6 条，实际 %d", len(got))
	}

	// 负数 limit 与 0 等价。
	got, err = s.RecentPlays(-3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 6 {
		t.Fatalf("负 limit 应等价默认，实际 %d", len(got))
	}
}

func TestHistoryClearPlayHistory(t *testing.T) {
	lib := openLibrary(t)
	base := time.Unix(1_700_000_000, 0)
	if err := lib.RecordPlay("a", base, "playback"); err != nil {
		t.Fatal(err)
	}
	s := NewHistory(lib)
	if err := s.ClearPlayHistory(); err != nil {
		t.Fatal(err)
	}
	got, err := s.RecentPlays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("清空后应无记录，实际 %d", len(got))
	}
}

func TestHistoryNilGuard(t *testing.T) {
	s := NewHistory(nil)
	if _, err := s.RecentPlays(10); err == nil {
		t.Fatal("缺资料库应报错")
	}
	if err := s.ClearPlayHistory(); err == nil {
		t.Fatal("缺资料库应报错")
	}
	var nilSvc *HistoryService
	if _, err := nilSvc.RecentPlays(10); err == nil {
		t.Fatal("nil 服务应报错")
	}
}
