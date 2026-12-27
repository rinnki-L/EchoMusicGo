// Package user_follow_message 对应上游 crates/echo-api/src/module/user_follow_message.rs：
// 私信文本历史（/msg.mobile/v3/msgtag/history）。不支持记录保留为
// unmapped_records，绝不丢弃整页或误判成空会话。
package user_follow_message

import "encoding/json"

// Message 对齐 user_follow_message.rs:29-35。
type Message struct {
	ID             string  `json:"id"`
	SenderID       uint64  `json:"sender_id"`
	SenderNickname string  `json:"sender_nickname"`
	Text           string  `json:"text"`
	SentAtSeconds  *uint64 `json:"sent_at_seconds"`
}

// History 对齐 user_follow_message.rs:52-58。
type History struct {
	Records         []Message         `json:"records"`
	Tag             *string           `json:"tag"`
	UnmappedRecords []json.RawMessage `json:"unmapped_records"`
	Ended           *bool             `json:"ended"`
}
