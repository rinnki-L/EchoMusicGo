// Package get_verify_info 对应上游 crates/echo-api/src/module/get_verify_info.rs：
// 拉取账号安全验证配置（POST /verifyservice/v3/get_verify_info，默认网关签名）。
// data:null 是业务失败，不当成畸形配置。
package get_verify_info

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

const opGetVerifyInfo = api.OpGetVerifyInfo

func init() {
	api.Register(api.Entry{
		Op:         opGetVerifyInfo,
		SnakeName:  "get_verify_info",
		Upstream:   "module/get_verify_info.rs",
		OriginHint: "gateway /verifyservice/v3/get_verify_info",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "get_verify_info 查询类型不匹配")
			}
			dto, err := Execute(ctx, c, id, *query)
			if err != nil {
				return nil, err
			}
			return dto, nil
		},
	})
}

// Query 对齐 module/get_verify_info.rs:9-12（deny_unknown_fields）。
type Query struct {
	EventID string `json:"event_id"`
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 module/get_verify_info.rs:83-112：校验事件 id → 组 body →
// 普通网关请求（上游用 client.request 默认 Origin::Gateway，不是 verifyservice 直连）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.VerificationConfiguration, error) {
	if strings.TrimSpace(q.EventID) == "" || len(q.EventID) > 4096 {
		return nil, apierr.New(apierr.KindInput, "验证事件无效")
	}
	body, err := json.Marshal(map[string]any{
		"eventid": q.EventID,
		"userid":  id.UserID,
		"platid":  2,
		"rtype":   1,
		"wasm":    1,
		"i":       "",
		"sid":     "",
		"edt":     "",
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/verifyservice/v3/get_verify_info",
		Method: http.MethodPost,
		Body:   body,
	})
	if reqErr != nil {
		return nil, apierr.Coerce(reqErr)
	}
	return Convert(raw)
}
