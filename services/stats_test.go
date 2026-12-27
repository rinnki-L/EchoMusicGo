package services

import (
	"context"
	"testing"
	"time"

	"probe/domain"
)

func TestStatsOverviewAggregatesAndRecent(t *testing.T) {
	lib := openLibrary(t)
	if err := lib.UpsertSongs([]domain.SongSummary{summaryOf("a", "甲"), summaryOf("b", "乙")}); err != nil {
		t.Fatal(err)
	}
	base := time.Now()
	for _, p := range []struct {
		id string
		at time.Time
	}{
		{"a", base.Add(-1 * time.Minute)},
		{"a", base.Add(-2 * time.Minute)},
		{"b", base.Add(-3 * time.Minute)},
	} {
		if err := lib.RecordPlay(p.id, p.at, "playback"); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewStats(lib, NewHistory(lib))
	res, err := svc.Overview(context.Background(), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.All.TotalPlays != 3 {
		t.Fatalf("全部次数=%d, want 3", res.Stats.All.TotalPlays)
	}
	if len(res.Stats.All.TopSongs) != 2 || res.Stats.All.TopSongs[0].Title != "甲" {
		t.Fatalf("歌曲榜不符: %+v", res.Stats.All.TopSongs)
	}
	// 最近活动按 SongID 去重后两条（a、b）。
	if len(res.Recent) != 2 {
		t.Fatalf("最近活动=%d, want 2", len(res.Recent))
	}
}

func TestStatsOverviewNilGuard(t *testing.T) {
	var svc *StatsService
	if _, err := svc.Overview(context.Background(), 10, 20); err == nil {
		t.Fatal("nil 服务应报错")
	}
	if _, err := NewStats(nil, nil).Overview(context.Background(), 10, 20); err == nil {
		t.Fatal("缺资料库应报错")
	}
}
