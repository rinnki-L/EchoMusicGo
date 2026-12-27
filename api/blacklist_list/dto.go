package blacklist_list

import "encoding/json"

// Entry 对齐 blacklist_list.rs:64-70：单条黑名单记录 + 原始 provider 记录。
type Entry struct {
	Key          *string         `json:"key"`
	Name         *string         `json:"name"`
	MixSongID    *string         `json:"mix_song_id"`
	CreatedAt    *string         `json:"created_at"`
	SourceRecord json.RawMessage `json:"source_record"`
}

// BlacklistPage 对齐 blacklist_list.rs:72-82：保留不完整/未知行与原始分页元数据。
type BlacklistPage struct {
	ResponseLabel  json.RawMessage            `json:"response_label"`
	Source         json.RawMessage            `json:"source"`
	ProviderFields map[string]json.RawMessage `json:"provider_fields"`
	Label          Label                      `json:"label"`
	Page           *uint32                    `json:"page"`
	PageSize       *uint32                    `json:"page_size"`
	Total          *uint64                    `json:"total"`
	Items          []Entry                    `json:"items"`
}
