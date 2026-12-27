package user_preference

import "encoding/json"

// WeightPreference 对齐 user_preference.rs:18-27。
//   - Encoded：原始权重串（字符串原样；对象转 JSON 文本）。
//   - Weights：Encoded 可解析为 map[string]f64 时的结果；空串 → 空 map；不可解析 → nil。
//   - Raw：原始 JSON 值，原样保留以便回写不改写未知结构。
type WeightPreference struct {
	Encoded *string            `json:"encoded"`
	Weights map[string]float64 `json:"weights"`
	Raw     json.RawMessage    `json:"raw"`
}

// Preferences 对齐 user_preference.rs:59-68。
type Preferences struct {
	RecommendationMode *string          `json:"recommendation_mode"`
	Gender             *string          `json:"gender"`
	Age                *string          `json:"age"`
	Languages          WeightPreference `json:"languages"`
	Styles             WeightPreference `json:"styles"`
	Recommendation     WeightPreference `json:"recommendation"`
}
