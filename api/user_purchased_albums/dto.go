package user_purchased_albums

import (
	"encoding/json"

	"probe/domain"
)

// PurchasedAlbum 对齐上游 PurchasedAlbum（album 是 serde flatten，故匿名嵌入）。
type PurchasedAlbum struct {
	domain.AlbumSummary
	PublicationCode   *uint32                    `json:"publication_code"`
	ProviderExtension map[string]json.RawMessage `json:"provider_extension"`
}
