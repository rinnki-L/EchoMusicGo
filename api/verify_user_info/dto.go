package verify_user_info

// Acknowledgement 对齐 verify_user_info.rs:43-46：成功即 acknowledged=true；
// 它不代表登录态，也不代表账号已授权（见包注释）。
type Acknowledgement struct {
	Acknowledged bool `json:"acknowledged"`
}
