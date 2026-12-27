package audio_match

import "probe/domain"

// RecognitionMatch 对齐上游 module/audio_match.rs:108-114 的 RecognitionMatch。
// Song 复用 domain.DiscoverySong（与推荐/每日推荐同构），可直接进队列播放。
// Confidence 是「1 - clamp(distance, 0, 1)」的展示分，不是服务端概率；
// 缺 distance 时 Confidence 为 nil（不冒充满置信度，见上游 :206-209）。
type RecognitionMatch struct {
	Song       domain.DiscoverySong `json:"song"`
	Distance   *float64             `json:"distance"`
	Confidence *float64             `json:"confidence"`
	TimeOffset *int64               `json:"time_offset"`
}
