package song_ranking

// Ranking 对齐 song_ranking.rs:22-37（端点独有 DTO）。
type Ranking struct {
	AlbumAudioID  *uint64       `json:"album_audio_id,omitempty"`
	PlatformNum   *uint64       `json:"platform_num,omitempty"`
	PlatformTotal *uint64       `json:"platform_total,omitempty"`
	Title1        string        `json:"title1"`
	Title2        string        `json:"title2"`
	Info          []Achievement `json:"info"`
}

type Achievement struct {
	Platform     *uint64 `json:"platform,omitempty"`
	RankingNum   *uint64 `json:"ranking_num,omitempty"`
	RankingTimes *uint64 `json:"ranking_times,omitempty"`
	PlatformName string  `json:"platform_name"`
	PlatformLogo string  `json:"platform_logo"`
	LastTime     string  `json:"last_time"`
}
