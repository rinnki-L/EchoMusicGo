package services

// 最近播放编排：从 SQLite 播放历史取记录，按 SongID 去重后关联歌曲元数据。
//
// 播放历史表（store/library.go 的 play_history）只存 song_id + played_at +
// source；歌名/歌手/封面来自 songs 缓存表。缓存缺失时（例如在本次改动前
// 播放、当时未缓存元数据）保留该记录并标记 HasMetadata=false，由界面显示
// 占位，绝不让整页查询失败。
//
// 去重口径：同一个 SongID 只保留最近一次播放（按时间倒序首次出现即最新）。
// 理由：最近播放是「我最近听过哪些歌」的视图，重复播放同一首会挤掉其它歌，
// 只留最新一次更贴近用户预期（与用户倾向一致）。

import (
	"fmt"
	"time"

	"probe/domain"
	"probe/store"
)

// RecentPlayEntry 是「最近播放」条目：播放时间 + 歌曲元数据。
type RecentPlayEntry struct {
	Song     domain.SongSummary
	PlayedAt time.Time
	Source   string
	// HasMetadata 为 false 表示歌曲缓存里没有这条记录，Song 只填了 ID。
	HasMetadata bool
}

// HistoryService 是播放历史的读取/清空入口。零值不可用，必须用 NewHistory。
type HistoryService struct {
	lib *store.Library
}

// NewHistory 构造播放历史服务；lib 是 SQLite 资料库。
func NewHistory(lib *store.Library) *HistoryService {
	return &HistoryService{lib: lib}
}

// RecentPlays 返回最近播放，按 SongID 去重保留最近一次。
// limit 语义与 store.Library.RecentPlays 一致（<=0 取 50，上限 500）；
// limit 是原始历史窗口大小，去重后条目数可能更少。
func (s *HistoryService) RecentPlays(limit int) ([]RecentPlayEntry, error) {
	if s == nil || s.lib == nil {
		return nil, fmt.Errorf("services: 缺少资料库")
	}
	records, err := s.lib.RecentPlays(limit)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}

	// 按时间倒序遍历：首次出现的 SongID 即该歌最近一次播放。
	order := make([]store.PlayRecord, 0, len(records))
	ids := make([]string, 0, len(records))
	seen := make(map[string]struct{}, len(records))
	for _, rec := range records {
		if rec.SongID == "" {
			continue
		}
		if _, ok := seen[rec.SongID]; ok {
			continue
		}
		seen[rec.SongID] = struct{}{}
		order = append(order, rec)
		ids = append(ids, rec.SongID)
	}
	if len(order) == 0 {
		return nil, nil
	}

	meta, err := s.lib.SongsByIDs(ids)
	if err != nil {
		return nil, err
	}

	out := make([]RecentPlayEntry, 0, len(order))
	for _, rec := range order {
		entry := RecentPlayEntry{PlayedAt: rec.PlayedAt, Source: rec.Source}
		if song, ok := meta[rec.SongID]; ok {
			entry.Song = song
			entry.HasMetadata = true
		} else {
			entry.Song.ID = rec.SongID
		}
		out = append(out, entry)
	}
	return out, nil
}

// ClearPlayHistory 清空全部播放历史。
func (s *HistoryService) ClearPlayHistory() error {
	if s == nil || s.lib == nil {
		return fmt.Errorf("services: 缺少资料库")
	}
	return s.lib.ClearPlayHistory()
}
