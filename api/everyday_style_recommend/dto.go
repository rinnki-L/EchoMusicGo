package everyday_style_recommend

import "probe/domain"

// StyleRecommendations 对齐 everyday_style_recommend.rs:44-48。
type StyleRecommendations struct {
	Songs  []domain.DiscoverySong `json:"songs"`
	Groups []Group                `json:"groups"`
}

type Group struct {
	Name  string `json:"name"`
	Child []Tag  `json:"child"`
}

type Tag struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Selected *uint32 `json:"selected,omitempty"`
}
