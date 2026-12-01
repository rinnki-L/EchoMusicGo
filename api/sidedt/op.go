// Package sidedt 对应上游 crates/echo-api/src/module/sidedt.rs（470c938）：
// 用同一份账号/设备快照在本地生成 SID/EDT 指纹，再把它交给 verify_user_info
// 提交验证码，最后把确认结果编码成 JSON 字节。
//
// QML 侧的 operation 名是 "sidedt"（lib.rs:255-258 / 615 / 741），入参类型与
// verify_user_info::Query 相同。
package sidedt

import (
	"context"
	"encoding/json"

	"probe/api"
	"probe/api/verify_user_info"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpSidedt,
		SnakeName:  "sidedt",
		Upstream:   "module/sidedt.rs",
		OriginHint: "verification",
		NewQuery:   func() any { return &verify_user_info.Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*verify_user_info.Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "sidedt 查询类型不匹配")
			}
			payload, apiErr := Execute(ctx, c, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return payload, nil
		},
	})
}

// Client 是 RequestEndpoint 的最小接口（与 verify_user_info.Client 同形）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 sidedt.rs:6-14：generate(identity) → verify_user_info::execute(...)
// → serde_json::to_vec(acknowledgement)。指纹只在本函数内生成一次。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q verify_user_info.Query) ([]byte, *apierr.ApiError) {
	fingerprint, err := apiutil.GenerateFingerprint(id)
	if err != nil {
		return nil, asApiError(err)
	}
	acknowledgement, apiErr := verify_user_info.ExecuteWithFingerprint(ctx, client, id, q, fingerprint)
	if apiErr != nil {
		return nil, apiErr
	}
	// serde_json::to_vec 等价：单字段对象，无缩进。
	payload, marshalErr := json.Marshal(acknowledgement)
	if marshalErr != nil {
		return nil, apierr.Encoding()
	}
	return payload, nil
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
