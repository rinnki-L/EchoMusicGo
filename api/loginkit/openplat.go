package loginkit

// 登录方式配置与 openplat 网关编排。
//
// 对齐上游 util/login_config.rs（固定 lite-app 标识，非用户 token）与
// util/login_protocol.rs:36-83 的 openplat。login_qq / login_openplat 共用。

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

// 上游 util/login_config.rs:3-5 的固定 lite-app 协议标识。
const (
	WXLiteAppID  = "wx72b795aca60ad321"
	WXLiteSecret = "33e486041e5e25729a4e3d2da7502f9a"
	QQLiteAppID  = "101706348"
)

// Authorization 对齐 login_protocol.rs:1-6 的第三方授权凭证（内存态，不落日志）。
type Authorization struct {
	OpenID      string `json:"openid"`
	AccessToken string `json:"access_token"`
}

// EndpointClient 是 openplat 需要的最小网关传输能力（apiutil.Client 天然满足）。
type EndpointClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Openplat 对齐 login_protocol.rs:36-83：清空账号态、装 t1/t2/openid/params/pk，
// POST /v6/login_by_openplat（router login.user.kugou.com）。返回原始响应与解密 seed。
// partner==1 时附带第三方 appid（QQ）。
func Openplat(ctx context.Context, client EndpointClient, id apiutil.Identity, partner uint32, auth Authorization) ([]byte, string, *apierr.ApiError) {
	if auth.OpenID == "" || auth.AccessToken == "" || len(auth.OpenID) > 4096 || len(auth.AccessToken) > 16384 {
		return nil, "", apierr.New(apierr.KindInput, "第三方登录凭证无效")
	}
	device := id
	device.UserID, device.Token, device.T1 = 0, "", ""
	now := uint64(time.Now().UnixMilli())
	envelope, err := apiutil.LoginParameterEnvelope(map[string]any{"access_token": auth.AccessToken}, now)
	if err != nil {
		return nil, "", asApiError(err)
	}
	t1, t2, err := Proofs(device, now)
	if err != nil {
		return nil, "", asApiError(err)
	}
	body := map[string]any{
		"dev":           device.DeviceName,
		"force_login":   1,
		"partnerid":     partner,
		"clienttime_ms": now,
		"t1":            t1,
		"t2":            t2,
		"t3":            T3,
		"openid":        auth.OpenID,
		"params":        envelope.Params,
		"pk":            envelope.PK,
	}
	if partner == 1 {
		body["third_appid"] = QQLiteAppID
	}
	payload, je := json.Marshal(body)
	if je != nil {
		return nil, "", apierr.Encoding()
	}
	raw, reqErr := client.RequestEndpoint(ctx, device, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v6/login_by_openplat",
		Router: "login.user.kugou.com",
		Method: http.MethodPost,
		Body:   payload,
	})
	if reqErr != nil {
		return nil, "", asApiError(reqErr)
	}
	return raw, envelope.Seed, nil
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}

// DecodeLoginResponse 对齐 login_qq.rs / login_openplat.rs 完全相同的 convert：
// DefaultDataEnvelope → success → WireAccount(secu_params/...) → DecodeSecret(seed)
// → AssembleAuthorization。两个端点共用，避免逐字重复。
func DecodeLoginResponse(raw []byte, seed string) (*domain.LoginAuthorization, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	root, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	account, err := DecodeAccountFields(obj)
	if err != nil {
		return nil, apierr.Decode()
	}
	secret, err := DecodeSecret(account.Secu, account.Token, seed)
	if err != nil {
		return nil, apierr.Decode()
	}
	return AssembleAuthorization(account, secret)
}
