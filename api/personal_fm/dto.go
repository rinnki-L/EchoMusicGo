package personal_fm

import (
	"encoding/json"

	"probe/domain"
)

// PersonalFmSongs 对齐 personal_fm.rs:149-154。
type PersonalFmSongs struct {
	Songs             []FmSong                   `json:"songs"`
	BatchMark         string                     `json:"batch_mark"`
	ProviderExtension map[string]json.RawMessage `json:"provider_extension"`
}

// FmSong 对齐 personal_fm.rs:155-160（#[serde(flatten)] song）。
type FmSong struct {
	domain.DiscoverySong
	PersonalFm FmMetadata `json:"personal_fm"`
}

// FmMetadata 对齐 personal_fm.rs:161-169。
type FmMetadata struct {
	Mark             string  `json:"mark"`
	Similarity       string  `json:"similarity"`
	Algorithm        string  `json:"algorithm"`
	ClimaxStartMS    *uint64 `json:"climax_start_ms"`
	ClimaxEndMS      *uint64 `json:"climax_end_ms"`
	ClimaxDurationMS *uint64 `json:"climax_duration_ms"`
}
