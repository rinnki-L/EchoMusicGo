package song_ranking_filter

import "encoding/json"

// Ranking 对齐 module/song_ranking_filter.rs 的 Ranking：上榜明细 list + 未建模键
// （provider_extension 保留服务端额外字段）。上游 extension 是 #[serde(flatten)]；
// 本仓库内部 DTO 统一用嵌套 provider_extension，不作为 wire 响应直接序列化。
type Ranking struct {
	List              []Achievement              `json:"list"`
	ProviderExtension map[string]json.RawMessage `json:"provider_extension,omitempty"`
}

// Achievement 对齐 song_ranking_filter.rs 的 Achievement：平台/地区 count 与
// top_ranking 分页明细。Option 字段的 nil 当前用 omitempty 省略；该 DTO 只供
// 内部消费，若未来直接作为协议 JSON 返回，应改为显式 null 以对齐上游。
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
