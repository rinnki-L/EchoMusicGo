// Package user_preference_update 对应上游
// crates/echo-api/src/module/user_preference_update.rs：差分字符串 patch（含显式空值）。
// 实测未改动模式的写入会 ack data=""；绝不自动重放写操作
// （user_preference_update.rs:1-2）。
package user_preference_update

import (
	"context"

	"probe/api"
	"probe/api/user_preference"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserPreferenceUpdate,
		SnakeName:  "user_preference_update",
		Upstream:   "module/user_preference_update.rs",
		OriginHint: "gateway.kugou.com /userpreferservice/v1/update_user_conf",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_preference_update 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_preference_update 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 user_preference_update.rs:9-18：每字段 Option<String>，
// 显式空串表示清空该偏好，nil 表示不变。
type Query struct {
	RecommendationMode *string
	Gender             *string
	Age                *string
	Languages          *string
	Styles             *string
	Recommendation     *string
}

// Client 与 user_preference 共用 request_grade 式传输。
type Client = user_preference.Client

// fields 对齐 user_preference_update.rs:29-45：按上游键名映射并过滤 nil；
// 全空 → 「偏好没有变化」。
func fields(q Query) (map[string]string, *apierr.ApiError) {
	out := map[string]string{}
	for _, field := range []struct {
		key   string
		value *string
	}{
		{"mode", q.RecommendationMode},
		{"gender", q.Gender},
		{"age", q.Age},
		{"lang", q.Languages},
		{"style", q.Styles},
		{"song_lang", q.Recommendation},
	} {
		if field.value != nil {
			out[field.key] = *field.value
		}
	}
	if len(out) == 0 {
		return nil, apierr.New(apierr.KindInput, "偏好没有变化")
	}
	return out, nil
}

// Execute 对齐 user_preference_update.rs:46-53：校验 → 差分 patch → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Acknowledgement, error) {
	changed, apiErr := fields(q)
	if apiErr != nil {
		return nil, apiErr
	}
	raw, apiErr := user_preference.Send(ctx, client, id, changed)
	if apiErr != nil {
		return nil, apiErr
	}
	ack, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return ack, nil
}
