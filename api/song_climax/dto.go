package song_climax

// ClimaxSegment 对齐 module/song_climax.rs:43-48：高潮段的起止毫秒与 hash。
type ClimaxSegment struct {
	StartMS *uint64 `json:"start_ms"`
	EndMS   *uint64 `json:"end_ms"`
	Hash    *string `json:"hash"`
}
