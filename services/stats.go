package services

// 听歌统计编排：把 store 的聚合（PlayStats）与最近播放柄接起来，供「听歌
// 统计」页一次取到「周/全部榜单 + 最近活动」。聚合口径全部在 store 层
// （见 store/stats.go），本层只做组装，不重复计算。

import (
	"context"
	"fmt"
	"time"

	"probe/store"
)

// StatsResult 是一次统计查询的结果：两个窗口 + 最近活动。
type StatsResult struct {
	Stats  store.PlayStats
	Recent []RecentPlayEntry
}

// StatsService 是听歌统计的读取入口。零值不可用，必须用 NewStats。
type StatsService struct {
	lib  *store.Library
	hist *HistoryService
}

// NewStats 构造统计服务；hist 用于「最近活动」（可为 nil，此时不返回活动）。
func NewStats(lib *store.Library, hist *HistoryService) *StatsService {
	return &StatsService{lib: lib, hist: hist}
}

// Overview 读取统计。limit 是每个榜单的条数（<=0 由 store 取默认 10），
// recentLimit 是最近活动窗口（去重前的历史条数）。ctx 用于取消检查。
func (s *StatsService) Overview(ctx context.Context, limit, recentLimit int) (StatsResult, error) {
	if s == nil || s.lib == nil {
		return StatsResult{}, fmt.Errorf("services: 缺少资料库")
	}
	if err := ctx.Err(); err != nil {
		return StatsResult{}, err
	}
	stats, err := s.lib.PlayStats(time.Now(), limit)
	if err != nil {
		return StatsResult{}, err
	}
	var recent []RecentPlayEntry
	if s.hist != nil {
		recent, err = s.hist.RecentPlays(recentLimit)
		if err != nil {
			return StatsResult{}, err
		}
	}
	return StatsResult{Stats: stats, Recent: recent}, nil
}
