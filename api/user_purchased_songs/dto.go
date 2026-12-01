package user_purchased_songs

import (
	"encoding/json"

	"probe/domain"
)

// PurchasedSong 对齐上游 PurchasedSong：SongSummary 是 serde flatten，
// 这里用匿名嵌入让 JSON 形态与上游一致。
type PurchasedSong struct {
	domain.SongSummary
	Metadata PurchasedSongMetadata `json:"metadata"`
}

// PurchasedSongMetadata 对齐上游 PurchasedSongMetadata（catalog 同样 flatten）。
type PurchasedSongMetadata struct {
	domain.CatalogSongFacts
	SourceFileName    string                     `json:"source_file_name"`
	Language          *string                    `json:"language"`
	Artists           []domain.ArtistDetail      `json:"artists"`
	ProviderExtension map[string]json.RawMessage `json:"provider_extension"`
}
