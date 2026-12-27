// Package user_preference_update 对应上游 module/user_preference_update.rs：
// 差分字符串补丁（含显式空值）。只提交有变化的字段；空补丁直接拒绝。
package user_preference_update

import (
	"context"

	"probe/api"
	"probe/api/preferencekit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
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
			client, ok := c.(preferencekit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_preference_update 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 user_preference_update.rs:11-19（deny_unknown_fields）。nil 表示不改该字段。
type Query struct {
	RecommendationMode *string
	Gender             *string
	Age                *string
	Languages          *string
	Styles             *string
	Recommendation     *string
}

// Acknowledgement 对齐 user_preference_update.rs:24-27。
type Acknowledgement struct {
	Updated bool `json:"updated"`
}

// fields 对齐 user_preference_update.rs:29-44。
func fields(q Query) (map[string]string, *apierr.ApiError) {
	out := map[string]string{}
	set := func(key string, v *string) {
		if v != nil {
			out[key] = *v
		}
	}
	set("mode", q.RecommendationMode)
	set("gender", q.Gender)
	set("age", q.Age)
	set("lang", q.Languages)
	set("style", q.Styles)
	set("song_lang", q.Recommendation)
	if len(out) == 0 {
		return nil, apierr.New(apierr.KindInput, "偏好没有变化")
	}
	return out, nil
}

// Execute 对齐 user_preference_update.rs:45-56。
func Execute(ctx context.Context, client preferencekit.Client, id apiutil.Identity, q Query) (*Acknowledgement, error) {
	fieldsMap, apiErr := fields(q)
	if apiErr != nil {
		return nil, apiErr
	}
	raw, apiErr := preferencekit.Send(ctx, client, id, fieldsMap)
	if apiErr != nil {
		return nil, apiErr
	}
	ack, cerr := Convert(raw)
	if cerr != nil {
		return nil, cerr
	}
	return ack, nil
}

// Convert 对齐 user_preference_update.rs:21-27。
func Convert(raw []byte) (*Acknowledgement, *apierr.ApiError) {
	var env jsonutil.AckEnvelope
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	return &Acknowledgement{Updated: true}, nil
}
