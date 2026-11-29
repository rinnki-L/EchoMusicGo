package song_ranking_filter

// Ranking 对齐 song_ranking_filter.rs:24-29。
type Ranking struct {
	List []Achievement `json:"list"`
}

type Achievement struct {
	Area         *uint64 `json:"area,omitempty"`
	Count        *uint64 `json:"count,omitempty"`
	Platform     *uint64 `json:"platform,omitempty"`
	TopRanking   *uint64 `json:"top_ranking,omitempty"`
	LogoPic      string  `json:"logo_pic"`
	Name         string  `json:"name"`
	PlatformName string  `json:"platform_name"`
	SharePic     string  `json:"share_pic"`
}
