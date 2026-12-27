package store

import (
	"errors"
	"testing"
	"time"

	"probe/domain"
)

func entryByKey(entries []StatEntry, key string) (StatEntry, bool) {
	for _, e := range entries {
		if e.Key == key {
			return e, true
		}
	}
	return StatEntry{}, false
}

func TestPlayStatsWeekAndAll(t *testing.T) {
	lib := openTempLibrary(t)
	songs := []domain.SongSummary{
		statsSong("s1", "甲", "歌手A", "al1", "专辑一"),
		statsSong("s2", "乙", "歌手B", "al1", "专辑一"),
		statsSong("s3", "丙", "歌手A", "al2", "专辑二"),
	}
	if err := lib.UpsertSongs(songs); err != nil {
		t.Fatal(err)
	}

	// 2026-12-27 是周日；本周一为 2026-12-21 00:00。
	now := time.Date(2026, 12, 27, 15, 0, 0, 0, time.Local)
	plays := []struct {
		id string
		at time.Time
	}{
		{"s1", now.Add(-1 * time.Hour)}, // 本周
		{"s1", now.Add(-2 * time.Hour)}, // 本周
		{"s2", now.Add(-3 * time.Hour)}, // 本周
		{"s3", now.AddDate(0, 0, -10)},  // 更早（上周或更前）
		{"s1", now.AddDate(0, 0, -11)},  // 更早
	}
	for _, p := range plays {
		if err := lib.RecordPlay(p.id, p.at, "playback"); err != nil {
			t.Fatal(err)
		}
	}

	st, err := lib.PlayStats(now, 10)
	if err != nil {
		t.Fatal(err)
	}

	// 全部：5 次；本周：3 次（s1 x2 + s2 x1）。
	if st.All.TotalPlays != 5 {
		t.Fatalf("全部次数=%d, want 5", st.All.TotalPlays)
	}
	if st.Week.TotalPlays != 3 {
		t.Fatalf("本周次数=%d, want 3", st.Week.TotalPlays)
	}

	// 全部歌曲榜：s1 3 次居首。
	if len(st.All.TopSongs) != 3 {
		t.Fatalf("全部歌曲榜 %d 项, want 3", len(st.All.TopSongs))
	}
	if st.All.TopSongs[0].Key != "s1" || st.All.TopSongs[0].PlayCount != 3 {
		t.Fatalf("全部歌曲榜首不符: %+v", st.All.TopSongs[0])
	}
	if st.All.TopSongs[0].Title != "甲" || st.All.TopSongs[0].Subtitle != "歌手A" {
		t.Fatalf("歌曲元数据未关联: %+v", st.All.TopSongs[0])
	}

	// 本周歌曲榜：s1 2 次，s2 1 次；s3 不在本周。
	if len(st.Week.TopSongs) != 2 {
		t.Fatalf("本周歌曲榜 %d 项, want 2: %+v", len(st.Week.TopSongs), st.Week.TopSongs)
	}
	if st.Week.TopSongs[0].Key != "s1" || st.Week.TopSongs[0].PlayCount != 2 {
		t.Fatalf("本周歌曲榜首不符: %+v", st.Week.TopSongs[0])
	}

	// 全部歌手榜：歌手A = s1(3) + s3(1) = 4，歌手B = 1。
	artistA, ok := entryByKey(st.All.TopArtists, "歌手a")
	if !ok || artistA.PlayCount != 4 {
		t.Fatalf("歌手A 次数不符: %+v (ok=%v)", artistA, ok)
	}
	// 全部专辑榜：专辑一 = s1(3) + s2(1) = 4；专辑二 = 1。
	album1, ok := entryByKey(st.All.TopAlbums, "al1")
	if !ok || album1.PlayCount != 4 {
		t.Fatalf("专辑一 次数不符: %+v (ok=%v)", album1, ok)
	}
	if album1.Title != "专辑一" {
		t.Fatalf("专辑标题未关联: %+v", album1)
	}

	// 本周歌手榜：歌手A = s1(2)，歌手B = s2(1)。
	weekA, ok := entryByKey(st.Week.TopArtists, "歌手a")
	if !ok || weekA.PlayCount != 2 {
		t.Fatalf("本周歌手A 次数不符: %+v", weekA)
	}
}

func TestPlayStatsEmpty(t *testing.T) {
	lib := openTempLibrary(t)
	st, err := lib.PlayStats(time.Now(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if st.All.TotalPlays != 0 || st.Week.TotalPlays != 0 {
		t.Fatalf("空库统计应全为 0: %+v", st)
	}
	if len(st.All.TopSongs) != 0 || len(st.All.TopArtists) != 0 || len(st.All.TopAlbums) != 0 {
		t.Fatalf("空库榜单应为空: %+v", st.All)
	}
}

func TestPlayStatsLimit(t *testing.T) {
	lib := openTempLibrary(t)
	now := time.Now()
	for i, id := range []string{"a", "b", "c", "d"} {
		if err := lib.UpsertSongs([]domain.SongSummary{statsSong(id, id, "X", "al", "专辑")}); err != nil {
			t.Fatal(err)
		}
		if err := lib.RecordPlay(id, now.Add(time.Duration(i)*time.Second), "playback"); err != nil {
			t.Fatal(err)
		}
	}
	st, err := lib.PlayStats(now, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.All.TopSongs) != 2 {
		t.Fatalf("limit=2 歌曲榜 %d 项, want 2", len(st.All.TopSongs))
	}
	// limit<=0 取默认 10，4 首以内全返回。
	st, err = lib.PlayStats(now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.All.TopSongs) != 4 {
		t.Fatalf("默认 limit 应返回全部 4 项, 实际 %d", len(st.All.TopSongs))
	}
}

func TestPlayStatsMissingMetadata(t *testing.T) {
	lib := openTempLibrary(t)
	now := time.Now()
	// 只记录播放、不缓存元数据：应保留为占位，不让整页失败。
	if err := lib.RecordPlay("ghost", now, "playback"); err != nil {
		t.Fatal(err)
	}
	st, err := lib.PlayStats(now, 10)
	if err != nil {
		t.Fatalf("元数据缺失不应让统计失败: %v", err)
	}
	if len(st.All.TopSongs) != 1 || st.All.TopSongs[0].Title != "未知曲目" {
		t.Fatalf("缺失元数据应占位「未知曲目」: %+v", st.All.TopSongs)
	}
	// 未知元数据无法归入歌手/专辑。
	if len(st.All.TopArtists) != 0 || len(st.All.TopAlbums) != 0 {
		t.Fatalf("未知元数据不应产生歌手/专辑项: %+v %+v", st.All.TopArtists, st.All.TopAlbums)
	}
}

func TestPlayStatsNilGuard(t *testing.T) {
	var lib *Library
	if _, err := lib.PlayStats(time.Now(), 10); !errors.Is(err, errNilStore) {
		t.Fatalf("零值 Library.PlayStats 应返回 errNilStore，得到 %v", err)
	}
}
