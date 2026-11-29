// Package user_info 对应上游 crates/echo-api/src/module/user_info.rs。
// 只透传身份白名单四字段：联系方式与第三方凭证一律丢弃。
package user_info

// wireData 对齐 user_info.rs:14-23 的 Data（严格白名单，无 phone/token）。
type wireData struct {
	StudentStatus     *uint32 `json:"student_status"`
	StudentSchool     string  `json:"student_school"`
	StudentExpireTime string  `json:"student_expire_time"`
	Tags              string  `json:"tags"`
}

// portraitBody 对齐 user_info.rs:59-61 的 json!({"clienttime":time,"token":token})。
// serde json! 保序：clienttime 先，token 后。
type portraitBody struct {
	Clienttime uint64 `json:"clienttime"`
	Token      string `json:"token"`
}

// requestBody 对齐 user_info.rs:66 的 body 字段顺序。
type requestBody struct {
	P          string `json:"p"`
	AppID      uint32 `json:"appid"`
	MID        string `json:"mid"`
	ClientVer  uint32 `json:"clientver"`
	Source     uint32 `json:"source"`
	ClientTime uint64 `json:"clienttime"`
	UUID       string `json:"uuid"`
	UserID     uint64 `json:"userid"`
	Key        string `json:"key"`
}
