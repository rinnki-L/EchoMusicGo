// Package user_grade_info 对齐上游 module/user_grade_info.rs：
// 账号等级信息（execute）。同文件的 Progress/report 由 api/user_grade_progress 承接。
package user_grade_info

import (
	"context"
	"encoding/json"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserGradeInfo,
		SnakeName:  "user_grade_info",
		Upstream:   "module/user_grade_info.rs",
		OriginHint: "userinfo.user.kugou.com /v2/get_grade_info",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_grade_info 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_grade_info 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐上游 Query：user_id 可选；缺省用当前账号 ID。
// 查询他人等级时上游保持匿名（不借用他人凭证），本包不注入 token。
type Query struct {
	UserID *uint64
}

// Execute 对齐 user_grade_info.rs:70-82 + 93-160：
// user_id 为 0 报 input；portrait = {"clienttime":秒,"userid":user_id}。
// now 为测试注入点，生产取系统秒级时钟。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*ListeningGrade, error) {
	userID := id.UserID
	if q.UserID != nil {
		userID = *q.UserID
	}
	if userID == 0 {
		return nil, apierr.New(apierr.KindInput, "账号不存在")
	}
	timestamp := nowSeconds()
	if len(now) > 0 {
		timestamp = now[0]
	}
	portraitPlain, err := json.Marshal(portraitQuery{Clienttime: timestamp, Userid: userID})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := Send(ctx, client, id, userID, portraitPlain, nil, timestamp)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

type portraitQuery struct {
	Clienttime uint64 `json:"clienttime"`
	Userid     uint64 `json:"userid"`
}
