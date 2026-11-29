package user_info

// UserIdentity 对齐上游 module/user_info.rs:24-30：身份展示白名单四字段。
// endpoint 独有 DTO，不放 domain/；序列化只含这四项，绝不含 phone/token。
type UserIdentity struct {
	StudentStatus     *uint32  `json:"student_status"`
	StudentSchool     string   `json:"student_school"`
	StudentExpireTime string   `json:"student_expire_time"`
	Tags              []string `json:"tags"`
}
