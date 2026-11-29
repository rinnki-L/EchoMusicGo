package song_climax

// ClimaxSegment 对齐 song_climax.rs:38-42。
type ClimaxSegment struct {
	StartMS *uint64 `json:"start_ms,omitempty"`
	EndMS   *uint64 `json:"end_ms,omitempty"`
	Hash    *string `json:"hash,omitempty"`
}
