package search_default

import "encoding/json"

// DefaultSearch 对齐 search_default.rs:33-41。
type DefaultSearch struct {
	Promotions        []Promotion     `json:"promotions"`
	FallbackExtension json.RawMessage `json:"fallback_extension,omitempty"`
}

type Promotion struct {
	ID                 *uint64 `json:"id,omitempty"`
	Title              string  `json:"title"`
	MainTitle          string  `json:"main_title"`
	Subtitle           string  `json:"subtitle"`
	JumpType           string  `json:"jump_type"`
	EncodedDestination string  `json:"encoded_destination"`
}
