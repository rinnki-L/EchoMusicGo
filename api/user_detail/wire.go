// Package user_detail 对应上游 crates/echo-api/src/module/user_detail.rs。
// wire 字段照抄上游响应，不按 Go 直觉改名；容错交给 jsonutil。
package user_detail

// wireData 对齐 user_detail.rs:14-67 的 Data。
// 指针字段对应 response::optional（null/不可解析 → nil，数字字符串精确解码），
// 字符串字段对应 response::text（null/对象 → 空串）。
type wireData struct {
	Nickname       string  `json:"nickname"`
	Pic            string  `json:"pic"`
	Gender         *uint32 `json:"gender"`
	VIPType        *uint32 `json:"vip_type"`
	Follows        *uint64 `json:"follows"`
	Fans           *uint64 `json:"fans"`
	Descri         string  `json:"descri"`
	Friends        *uint64 `json:"friends"`
	PGrade         *uint32 `json:"p_grade"`
	Duration       *uint64 `json:"duration"`
	HVisitors      *uint64 `json:"hvisitors"`
	RTime          *uint64 `json:"rtime"`
	Province       string  `json:"province"`
	City           string  `json:"city"`
	Loc            string  `json:"loc"`
	Birthday       string  `json:"birthday"`
	KQTalent       *uint32 `json:"kq_talent"`
	ActorStatus    *uint32 `json:"actor_status"`
	BizStatus      *uint32 `json:"biz_status"`
	TMStarStatus   *uint32 `json:"tme_star_status"`
	SingerStatus   *uint32 `json:"singer_status"`
	IsStar         *int32  `json:"is_star"`
	AuthInfo       string  `json:"auth_info"`
	AuthInfoTalent string  `json:"auth_info_talent"`
	AuthInfoSinger string  `json:"auth_info_singer"`
}

// portraitBody 对齐 user_detail.rs:68-72 的 Portrait（serde 字段顺序 token, clienttime）。
type portraitBody struct {
	Token      string `json:"token"`
	Clienttime uint64 `json:"clienttime"`
}

// requestBody 对齐 user_detail.rs:73-79 的 Body。
type requestBody struct {
	VisitTime uint64 `json:"visit_time"`
	UserType  uint32 `json:"usertype"`
	P         string `json:"p"`
	UserID    uint64 `json:"userid"`
}
