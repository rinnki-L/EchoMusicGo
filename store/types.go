package store

// Device 是设备身份快照，字段对齐上游 services/network/DeviceIdentity.cpp
// （470c938）：GUID 32 位小写 hex；MID 是 GUID 的 MD5 十进制；DFID 由
// register_dev 分配，未注册前为 "-"。
type Device struct {
	GUID              string `json:"guid"`
	MID               string `json:"mid"`
	DFID              string `json:"dfid"`
	MAC               string `json:"mac"`
	UUID              string `json:"uuid"`
	DeviceName        string `json:"device_name"`
	RenderFingerprint string `json:"render_fingerprint"`
}

// Credentials 是登录态。Token 属于凭证：文件必须以 0600 写入，
// 绝不进入日志或 error 文本（AGENTS.md 硬约束）。
type Credentials struct {
	UserID            uint64 `json:"user_id"`
	Token             string `json:"token"`
	RefreshCredential string `json:"refresh_credential,omitempty"`
	Nickname          string `json:"nickname,omitempty"`
	AvatarURL         string `json:"avatar_url,omitempty"`
	SavedAtUnix       uint64 `json:"saved_at_unix"`
}

// SearchHistory 是最近的搜索词，最新在前（界面最多展示 N 条）。
type SearchHistory struct {
	Terms []string `json:"terms"`
}
