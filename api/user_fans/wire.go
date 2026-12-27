// Package user_fans 对应上游 crates/echo-api/src/module/user_fans.rs：
// 当前账号「粉丝」列表（v2/fans_list，request_grade 传输）。
package user_fans

type wireRow struct {
	UserID     uint64  `json:"userid"`
	Nickname   string  `json:"nickname"`
	Pic        string  `json:"pic"`
	SourceDesc string  `json:"source_desc"`
	Grade      *uint32 `json:"grade"`
	IsFriend   *uint32 `json:"is_friend"`
	KQTalent   *uint32 `json:"kq_talent"`
	IsStar     *int32  `json:"is_star"`
	VIPType    *uint32 `json:"vip_type"`
	UserType   *uint32 `json:"user_type"`
}

type wireData struct {
	Total *uint64 `json:"total"`
	Lists any     `json:"lists"`
}
