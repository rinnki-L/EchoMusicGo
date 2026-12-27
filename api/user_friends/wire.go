// Package user_friends 对应上游 crates/echo-api/src/module/user_friends.rs：
// 当前账号「好友」（互相关注）列表（v1/friends_list）。
// lists 无非空样本数组时，原样保留为 unmapped_entries，绝不伪造行。
package user_friends

type wireRow struct {
	UserID     uint64  `json:"userid"`
	Nickname   string  `json:"nickname"`
	Pic        string  `json:"pic"`
	SourceDesc string  `json:"source_desc"`
	Grade      *uint32 `json:"grade"`
	KQTalent   *uint32 `json:"kq_talent"`
	IsStar     *int32  `json:"is_star"`
	VIPType    *uint32 `json:"vip_type"`
	UserType   *uint32 `json:"user_type"`
}

type wireData struct {
	Total   *uint64 `json:"total"`
	Lists   any     `json:"lists"`
	ListVer *uint64 `json:"list_ver"`
}
