package discovery_card_recommend

import "encoding/json"

// Convert 对齐 discovery_cards.rs:402-409：recommend 无 DTO，直接透传代理
// 汇总后的 JSON（含 responses/batch_count/remaining）。
func Convert(raw []byte) json.RawMessage { return json.RawMessage(raw) }
