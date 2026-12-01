package verify_user_info

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpVerifyUserInfo,
		SnakeName:  "verify_user_info",
		Upstream:   "module/verify_user_info.rs",
		OriginHint: "verification",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "verify_user_info 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, c, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 verify_user_info.rs:12-18（deny_unknown_fields 的入参）。
// Proof 是验证码，属于一次性凭证：不进日志、不进错误信息。
type Query struct {
	EventID    string `json:"event_id"`
	VerifyType uint32 `json:"verify_type"`
	Proof      string `json:"proof"`
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 是注册表入口：对齐 sidedt.rs:6-11 的顺序——先本地生成 SID/EDT 指纹，
// 再由 verify_user_info 校验入参并发请求。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Acknowledgement, *apierr.ApiError) {
	fingerprint, err := apiutil.GenerateFingerprint(id)
	if err != nil {
		return nil, asApiError(err)
	}
	return ExecuteWithFingerprint(ctx, client, id, q, fingerprint)
}

// ExecuteWithFingerprint 对齐 verify_user_info.rs:103-158：校验入参 → 组
// v_type 专属信封 → 装配 /v4/verify_user_info → Convert。
// 指纹只在本次请求里用一次，不落盘、不进日志。
func ExecuteWithFingerprint(ctx context.Context, client Client, id apiutil.Identity, q Query, fingerprint apiutil.Fingerprint) (*Acknowledgement, *apierr.ApiError) {
	if apiErr := validate(q); apiErr != nil {
		return nil, apiErr
	}
	body, apiErr := buildBody(id, q, fingerprint)
	if apiErr != nil {
		return nil, apiErr
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginVerification,
		Path:   "/v4/verify_user_info",
		Method: http.MethodPost,
		Params: map[string]string{"clientver": "11510"},
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, asApiError(err)
	}
	return Convert(raw)
}

// validate 对齐 verify_user_info.rs:109-118：事件/验证码先查空（trim 后）再查
// 字节长度上限；v_type 只允许 23/32。
func validate(q Query) *apierr.ApiError {
	if strings.TrimSpace(q.EventID) == "" || len(q.EventID) > 4096 ||
		strings.TrimSpace(q.Proof) == "" || len(q.Proof) > 16384 {
		return apierr.New(apierr.KindInput, "验证事件或验证码无效")
	}
	if q.VerifyType != 23 && q.VerifyType != 32 {
		return apierr.New(apierr.KindInput, "此验证类型不能提交验证码")
	}
	return nil
}

// buildBody 对齐 verify_user_info.rs:119-130：32 用 {"code":proof} 信封并额外写
// code 字段，23 用空信封写 verifycode；其余字段（eventid/userid/platid/v_type/
// wasm/i/sid/edt/pk/params）两种类型一致。
func buildBody(id apiutil.Identity, q Query, fingerprint apiutil.Fingerprint) ([]byte, *apierr.ApiError) {
	var envelope any = map[string]any{}
	if q.VerifyType == 32 {
		envelope = map[string]any{"code": q.Proof}
	}
	pk, params, err := apiutil.VerificationEnvelope(envelope)
	if err != nil {
		return nil, asApiError(err)
	}
	body := map[string]any{
		"eventid": q.EventID,
		"userid":  id.UserID,
		"platid":  2,
		"v_type":  q.VerifyType,
		"wasm":    1,
		"i":       "",
		"sid":     fingerprint.SID,
		"edt":     fingerprint.EDT,
		"pk":      pk,
		"params":  params,
	}
	if q.VerifyType == 32 {
		body["code"] = q.Proof
	} else {
		body["verifycode"] = q.Proof
	}
	encoded, marshalErr := json.Marshal(body)
	if marshalErr != nil {
		return nil, apierr.Encoding()
	}
	return encoded, nil
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
