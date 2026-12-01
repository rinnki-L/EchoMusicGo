// Package user_grade_progress 对齐上游 module/user_grade_info.rs:64-69/83-92
// 的 Progress/report（operation=UserGradeProgress，module 文件名不同见 03 清单 ⚠）。
// 这是「上报听歌时长」的写端点，不是只读查询。
package user_grade_progress

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"probe/api"
	"probe/api/user_grade_info"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserGradeProgress,
		SnakeName:  "user_grade_progress",
		Upstream:   "module/user_grade_info.rs",
		OriginHint: "userinfo.user.kugou.com /v2/get_grade_info (report)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_grade_progress 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_grade_progress 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐上游 Progress：baseline_seconds / increment_seconds。
type Query struct {
	BaselineSeconds  uint64
	IncrementSeconds uint64
}

// Client 需要 request_grade 式传输（与查询端点共用）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 user_grade_info.rs:83-92：未登录拒绝；portrait 带 token 与
// md5("{baseline}{increment}00")，共享 execute_mode 的 body/endpoint 装配。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*user_grade_info.ListeningGrade, error) {
	if id.Token == "" {
		return nil, apierr.New(apierr.KindInput, "听歌时长同步需要登录")
	}
	if id.UserID == 0 {
		return nil, apierr.New(apierr.KindInput, "账号不存在")
	}
	digest := md5Hex([]byte(fmt.Sprintf("%d%d00", q.BaselineSeconds, q.IncrementSeconds)))
	portraitPlain, err := json.Marshal(portraitReport{Token: id.Token, Md5: digest})
	if err != nil {
		return nil, apierr.Encoding()
	}
	progress := &user_grade_info.Progress{
		BaselineSeconds:  q.BaselineSeconds,
		IncrementSeconds: q.IncrementSeconds,
	}
	raw, err := user_grade_info.Send(ctx, client, id, id.UserID, portraitPlain, progress, firstNow(now))
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

func firstNow(now []uint64) uint64 {
	if len(now) > 0 {
		return now[0]
	}
	return uint64(time.Now().Unix())
}

type portraitReport struct {
	Token string `json:"token"`
	Md5   string `json:"md5"`
}

func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}
