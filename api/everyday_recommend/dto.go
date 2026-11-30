package everyday_recommend

import "probe/domain"

// DailyRecommendations 对齐 everyday_recommend.rs:18-22。
type DailyRecommendations struct {
	Songs    []domain.DiscoverySong `json:"songs"`
	Date     string                 `json:"date"`
	Subtitle string                 `json:"subtitle"`
}
