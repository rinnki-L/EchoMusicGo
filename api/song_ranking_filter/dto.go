package song_ranking_filter

import "encoding/json"

// Ranking 对齐 module/song_ranking_filter.rs 的 Ranking：上榜明细 list + 未建模键
// （provider_extension 保留服务端额外字段）。
type Ranking struct {
	List              []Achievement              `json:"list"`
	ProviderExtension map[string]json.RawMessage `json:"provider_extension,omitempty"`
}

// Achievement 对齐 song_ranking_filter.rs 的 Achievement：平台/地区 count 与
// top_ranking 分页明细。
type Achievement struct {
	Area              *uint64                    `json:"area,omitempty"`
	Count             *uint64                    `json:"count,omitempty"`
	Platform          *uint64                    `json:"platform,omitempty"`
	TopRanking        *uint64                    `json:"top_ranking,omitempty"`
	LogoPic           string                     `json:"logo_pic"`
	Name              string                     `json:"name"`
	PlatformName      string                     `json:"platform_name"`
	SharePic          string                     `json:"share_pic"`
	ProviderExtension map[string]json.RawMessage `json:"provider_extension,omitempty"`
}
