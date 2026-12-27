package song_ranking_filter

import "encoding/json"

// wire 对齐 module/song_ranking_filter.rs:19-27：status 严格标量，errcode 可选，
// data 走 object 语义（解码失败 → 零值 Ranking）。
type wire struct {
	Status  uint32          `json:"status"`
	Errcode *int64          `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

// wireRanking 对齐 song_ranking_filter.rs:29-35：list 是上榜明细；其余键进 extension。
type wireRanking struct {
	List []wireAchievement `json:"list"`
}

// wireAchievement 对齐 song_ranking_filter.rs:37-53。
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
