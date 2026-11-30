package user_vip_detail

import "encoding/json"

// MembershipProduct 对齐上游 module/user_vip_detail.rs:67-82。
// 日期是本地无时区时间，只把第 10 位空格换成 T，不校验日历、不伪造 UTC。
type MembershipProduct struct {
	Active         *bool                      `json:"active"`
	ActiveCode     *uint32                    `json:"active_code"`
	Paid           *bool                      `json:"paid"`
	PaidCode       *uint32                    `json:"paid_code"`
	YearCode       *uint32                    `json:"year_code"`
	DailyQuota     *uint64                    `json:"daily_quota"`
	QuotaExtension map[string]json.RawMessage `json:"quota_extension"`
	Extension      map[string]json.RawMessage `json:"extension"`
	Product        string                     `json:"product"`
	Business       string                     `json:"business"`
	BeginsAt       *string                    `json:"begins_at"`
	ExpiresAt      *string                    `json:"expires_at"`
}

// Memberships 对齐上游 module/user_vip_detail.rs:83-98。
type Memberships struct {
	UserID          *uint64                    `json:"user_id"`
	VipTypeCode     *uint32                    `json:"vip_type_code"`
	UserTypeCode    *uint32                    `json:"user_type_code"`
	MembershipGrade *uint32                    `json:"membership_grade"`
	MembershipScore *uint64                    `json:"membership_score"`
	AnnualTypeCode  *uint32                    `json:"annual_type_code"`
	Extension       map[string]json.RawMessage `json:"extension"`
	DeluxeBeginsAt  *string                    `json:"deluxe_begins_at"`
	SuperBeginsAt   *string                    `json:"super_begins_at"`
	DeluxeExpiresAt *string                    `json:"deluxe_expires_at"`
	SuperExpiresAt  *string                    `json:"super_expires_at"`
	Products        []MembershipProduct        `json:"products"`
}
