package favorite_count

// Count 对齐 favorite_count.rs:17-24。
type Count struct {
	MixSongID *uint64 `json:"mixsongid,omitempty"`
	Count     *uint64 `json:"count,omitempty"`
	CountText string  `json:"count_text"`
}
