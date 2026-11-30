// Package song_ranking_filter 对应上游 module/song_ranking_filter.rs（排行榜筛选）。
package song_ranking_filter

import "encoding/json"

type wire struct {
	Status  uint32          `json:"status"`
	Errcode *int64          `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

type wireRanking struct {
	List []wireAchievement `json:"list"`
}

type wireAchievement struct {
	Area         *uint64 `json:"area"`
	Count        *uint64 `json:"count"`
	Platform     *uint64 `json:"platform"`
	TopRanking   *uint64 `json:"top_ranking"`
	LogoPic      string  `json:"logo_pic"`
	Name         string  `json:"name"`
	PlatformName string  `json:"platform_name"`
	SharePic     string  `json:"share_pic"`
}
