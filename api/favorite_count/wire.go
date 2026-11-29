// Package favorite_count 对应上游 module/favorite_count.rs（收藏数）。
package favorite_count

type wire struct {
	Status  uint32 `json:"status"`
	Errcode int64  `json:"errcode"`
	Data    struct {
		List []wireCount `json:"list"`
	} `json:"data"`
}

type wireCount struct {
	MixSongID *uint64 `json:"mixsongid"`
	Count     *uint64 `json:"count"`
	CountText string  `json:"count_text"`
}
