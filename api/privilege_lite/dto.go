package privilege_lite

import "probe/domain"

// EncodedFile 对齐 privilege_lite.rs:157-161。
type EncodedFile struct {
	Hash      *string `json:"hash"`
	SizeBytes *uint64 `json:"size_bytes"`
}

// QualityVariant 对齐 privilege_lite.rs:162-179。
type QualityVariant struct {
	Message       string  `json:"message"`
	ErrorCode     *int64  `json:"error_code"`
	Hash          string  `json:"hash"`
	Quality       string  `json:"quality"`
	Level         *uint32 `json:"level"`
	Privilege     *uint32 `json:"privilege"`
	ServiceStatus *uint32 `json:"service_status"`
	FailureCode   *uint32 `json:"failure_code"`
	PaymentType   *uint32 `json:"payment_type"`
	PriceUnits    *uint32 `json:"price_units"`
	DurationMS    *uint64 `json:"duration_ms"`
	SizeBytes     *uint64 `json:"size_bytes"`
	BitRateBPS    *uint64 `json:"bit_rate_bps"`
	Extension     string  `json:"extension"`
	CoverURL      string  `json:"cover_url"`
}

// ResourcePrivileges 对齐 privilege_lite.rs:180-199。
type ResourcePrivileges struct {
	ID                    *uint64              `json:"id"`
	AlbumID               string               `json:"album_id"`
	SongID                *uint64              `json:"song_id"`
	Hash                  string               `json:"hash"`
	DisplayName           string               `json:"display_name"`
	ArtistText            string               `json:"artist_text"`
	AlbumTitle            *string              `json:"album_title"`
	Primary               QualityVariant       `json:"primary"`
	Variants              []QualityVariant     `json:"variants"`
	OggStandard           *EncodedFile         `json:"ogg_standard"`
	OggHigh               *EncodedFile         `json:"ogg_high"`
	Preview               *domain.PreviewRange `json:"preview"`
	QualityMap            *domain.QualityMap   `json:"quality_map"`
	ResourceError         *int64               `json:"resource_error"`
	ResourceMessage       string               `json:"resource_message"`
	Language              string               `json:"language"`
	PresentationExtension map[string]any       `json:"presentation_extension"`
}
