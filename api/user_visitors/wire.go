// Package user_visitors 对应上游 crates/echo-api/src/module/user_visitors.rs：
// 当前账号首页访客列表（v2/get_visitors）。自带 clientver10672 与独立签名 query，
// 不复用 relation DTO 或默认注入。
package user_visitors

type wireRow struct {
	UserID       uint64  `json:"userid"`
	SingerID     *uint64 `json:"singerid"`
	Nickname     string  `json:"nickname"`
	Pic          string  `json:"pic"`
	SourceDesc   string  `json:"source_desc"`
	VisitTime    *uint64 `json:"visit_time"`
	SingerStatus *uint32 `json:"singer_status"`
	VIPType      *uint32 `json:"vip_type"`
	UserType     *uint32 `json:"user_type"`
}

type wireData struct {
	List      any     `json:"list"`
	Total     *uint64 `json:"total"`
	Next      *uint32 `json:"next"`
	HVisitors *uint64 `json:"hvisitors"`
}
