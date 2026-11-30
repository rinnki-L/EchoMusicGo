package user_preference

// WeightPreference 对齐 user_preference.rs:26-31。
// encoded 是保留的原始权重字符串；weights 是尽力解析结果（解析不了就 nil）；
// raw 原样保留未知 ID 与非法编码。
type WeightPreference struct {
	Encoded *string            `json:"encoded"`
	Weights map[string]float64 `json:"weights"`
	Raw     any                `json:"raw"`
}

// Preferences 对齐 user_preference.rs:57-65。
type Preferences struct {
	RecommendationMode *string          `json:"recommendation_mode"`
	Gender             *string          `json:"gender"`
	Age                *string          `json:"age"`
	Languages          WeightPreference `json:"languages"`
	Styles             WeightPreference `json:"styles"`
	Recommendation     WeightPreference `json:"recommendation"`
}
