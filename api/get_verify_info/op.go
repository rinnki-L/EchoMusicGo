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

func init() {
	api.Register(api.Entry{
		Op:         api.OpGetVerifyInfo,
		SnakeName:  "get_verify_info",
		Upstream:   "module/get_verify_info.rs",
		OriginHint: "gateway",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "get_verify_info 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, c, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 get_verify_info.rs:9-13。
type Query struct {
	EventID string
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

type requestBody struct {
	EventID string `json:"eventid"`
	UserID  uint64 `json:"userid"`
	PlatID  uint32 `json:"platid"`
	RType   uint32 `json:"rtype"`
	Wasm    uint32 `json:"wasm"`
	I       string `json:"i"`
	Sid     string `json:"sid"`
	Edt     string `json:"edt"`
}

func buildBody(id apiutil.Identity, q Query) ([]byte, *apierr.ApiError) {
	b, err := json.Marshal(requestBody{
		EventID: q.EventID,
		UserID:  id.UserID,
		PlatID:  2,
		RType:   1,
		Wasm:    1,
		I:       "",
		Sid:     "",
		Edt:     "",
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return b, nil
}

// Execute 对齐 get_verify_info.rs:93-114。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.VerificationConfiguration, *apierr.ApiError) {
	if strings.TrimSpace(q.EventID) == "" || len(q.EventID) > 4096 {
		return nil, apierr.New(apierr.KindInput, "验证事件无效")
	}
	body, apiErr := buildBody(id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/verifyservice/v3/get_verify_info",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, asApiError(err)
	}
	return Convert(raw)
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
