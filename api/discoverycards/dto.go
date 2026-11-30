package discoverycards

import (
	"encoding/json"

	"probe/domain"
)

// SubRequest 对齐 discovery_cards.rs:46-53。字段顺序即序列化顺序：
// 代理 body 的字节会进入外层签名，必须与上游一致。
// path/params 仅供单卡直连复用，不参与 JSON 序列化（上游从 sub.url 反解）。
type SubRequest struct {
	URL     string `json:"url"`
	Body    string `json:"body"`
	Method  string `json:"method"`
	Headers string `json:"headers"`
	Module  string `json:"module"`

	path   string
	params map[string]string
}

// Preview 对齐 discovery_cards.rs:234-236（groups[].preview[]）。
type Preview struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
}

// Group 对齐 discovery_cards.rs:240-248：标签分组，id 是原始 label_id
// （可能是数字或字符串，原样保留）。
type Group struct {
	ID                json.RawMessage `json:"id"`
	Title             string          `json:"title"`
	Description       string          `json:"description"`
	CoverURL          string          `json:"cover_url"`
	Color             string          `json:"color"`
	StartIndex        int             `json:"start_index"`
	SongCount         int             `json:"song_count"`
	Preview           []Preview       `json:"preview"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

// Card 对齐 discovery_cards.rs:165-175。items 上游恒为空 Vec。
type Card struct {
	ID                uint32                 `json:"id"`
	Title             string                 `json:"title"`
	Description       string                 `json:"description"`
	Songs             []domain.DiscoverySong `json:"songs"`
	Items             []any                  `json:"items"`
	Groups            []Group                `json:"groups"`
	Count             *uint64                `json:"count"`
	ProviderExtension json.RawMessage        `json:"provider_extension"`
}
