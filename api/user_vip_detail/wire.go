// Package user_vip_detail 对应上游 crates/echo-api/src/module/user_vip_detail.rs。
// 会员信息与 Profile 独立解析；extension 保留上游未知字段（对齐 flatten）。
package user_vip_detail

// wireQuota 对齐 user_vip_detail.rs:9-15 的 Quota。
type wireQuota struct {
	Total *uint64 `json:"total"`
}

// wireBusinessVip 对齐 user_vip_detail.rs:16-37 的 BusinessVip。
// 只登记已知字段；扩展字段由 convert 从原始 map 中收集。
type wireBusinessVip struct {
	IsVIP         *uint32   `json:"is_vip"`
	ProductType   string    `json:"product_type"`
	IsPaidVIP     *uint32   `json:"is_paid_vip"`
	YType         *uint32   `json:"y_type"`
	VipLimitQuota wireQuota `json:"vip_limit_quota"`
	BusiType      string    `json:"busi_type"`
	VipBeginTime  string    `json:"vip_begin_time"`
	VipEndTime    string    `json:"vip_end_time"`
}

// wireData 对齐 user_vip_detail.rs:38-66 的 Data。
type wireData struct {
	UserID         *uint64           `json:"userid"`
	VipType        *uint32           `json:"vip_type"`
	UserType       *uint32           `json:"user_type"`
	SVipLevel      *uint32           `json:"svip_level"`
	SVipScore      *uint64           `json:"svip_score"`
	UserYType      *uint32           `json:"user_y_type"`
	VipBeginTime   string            `json:"vip_begin_time"`
	SuVipBeginTime string            `json:"su_vip_begin_time"`
	VipEndTime     string            `json:"vip_end_time"`
	SuVipEndTime   string            `json:"su_vip_end_time"`
	BusiVIP        []wireBusinessVip `json:"busi_vip"`
}
