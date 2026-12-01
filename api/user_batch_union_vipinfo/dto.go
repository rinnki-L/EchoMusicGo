package user_batch_union_vipinfo

import "encoding/json"

// AuthorProducts 对齐 6635fda 版 AuthorProducts（user_id/products）。
type AuthorProducts struct {
	UserID   string       `json:"user_id"`
	Products []Membership `json:"products"`
}

// Membership 对齐 6635fda 版 Membership：
// business ← wire.busi_type，paid_code ← wire.is_paid_vip，paid ← boolean(paid_code)，
// active/active_code ← wire.is_vip，year_code ← wire.y_type。
// 这是相对 470c938 的字段变更（新增 business/paid/paid_code），按新版移植。
type Membership struct {
	Business   string                     `json:"business"`
	Product    string                     `json:"product"`
	ActiveCode *uint32                    `json:"active_code"`
	Active     *bool                      `json:"active"`
	PaidCode   *uint32                    `json:"paid_code"`
	Paid       *bool                      `json:"paid"`
	YearCode   *uint32                    `json:"year_code"`
	Extension  map[string]json.RawMessage `json:"extension"`
}
