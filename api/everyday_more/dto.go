package everyday_more

import "probe/domain"

// More 对齐 everyday_more.rs:26-29：追加一批歌曲与上报条数。
type More struct {
	Songs         []domain.DiscoverySong `json:"songs"`
	ReportedCount *uint64                `json:"reported_count"`
}
