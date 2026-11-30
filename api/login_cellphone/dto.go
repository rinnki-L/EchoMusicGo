package login_cellphone

import "probe/domain"

// Result 是验证码登录端点的端点独有 DTO：成功登录返回 Authorization，
// error_code==34175 时返回 select_account 选号候选（对齐 module/login_cellphone.rs:124-147）。
type Result struct {
	Authorization *domain.LoginAuthorization `json:"authorization,omitempty"`
	SelectAccount *SelectAccount             `json:"select_account,omitempty"`
}

// SelectAccount 对齐 module/login_cellphone.rs:139-143（state=select_account）。
type SelectAccount struct {
	Candidates []Candidate `json:"candidates"`
}

// Candidate 对齐 module/login_cellphone.rs:108-139 的固定向量形状。
type Candidate struct {
	UserID    uint64  `json:"user_id"`
	Nickname  string  `json:"nickname"`
	AvatarURL string  `json:"avatar_url"`
	Username  string  `json:"username"`
	AppID     *uint64 `json:"app_id"`
}
