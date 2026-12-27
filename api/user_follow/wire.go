// Package user_follow 对应上游 crates/echo-api/src/module/user_follow.rs：
// 当前账号「关注」列表（v4/follow_list）。行可含纯歌手条目（userid=0）。
package user_follow

type wireRow struct {
	UserID     uint64  `json:"userid"`
	Nickname   string  `json:"nickname"`
	Pic        string  `json:"pic"`
	SourceDesc string  `json:"source_desc"`
	Grade      *uint32 `json:"grade"`
	IsFriend   *uint32 `json:"is_friend"`
	SingerID   *uint64 `json:"singerid"`
	KQTalent   *uint32 `json:"kq_talent"`
	IsStar     *int32  `json:"is_star"`
	VIPType    *uint32 `json:"vip_type"`
	UserType   *uint32 `json:"user_type"`
	IdenType   *uint32 `json:"iden_type"`
}

type wireData struct {
	Total *uint64 `json:"total"`
	Lists any     `json:"lists"`
}
