// Package song_ranking 对应上游 module/song_ranking.rs（歌曲排行榜信息）。
package song_ranking

import "encoding/json"

type wire struct {
	Status  uint32          `json:"status"`
	Errcode *int64          `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

type wireRanking struct {
	AlbumAudioID  *uint64           `json:"album_audio_id"`
	PlatformNum   *uint64           `json:"platform_num"`
	PlatformTotal *uint64           `json:"platform_total"`
	Title1        string            `json:"title1"`
	Title2        string            `json:"title2"`
	Info          []wireAchievement `json:"info"`
}

type wireAchievement struct {
	Platform     *uint64 `json:"platform"`
	RankingNum   *uint64 `json:"ranking_num"`
	RankingTimes *uint64 `json:"ranking_times"`
	PlatformName string  `json:"platform_name"`
	PlatformLogo string  `json:"platform_logo"`
	LastTime     string  `json:"last_time"`
}
