// Package login_device 对应上游 crates/echo-api/src/module/login_device.rs：
// 当前账号的登录设备列表（POST /v2/get_dev，x-router 指向 userinfoservice）。
// 响应只映射到 domain.LoginDevice；信封里加密的 token 与传输指纹绝不进入
// 日志或界面文案（login_device.rs:1-2）。
package login_device

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLoginDevice,
		SnakeName:  "login_device",
		Upstream:   "module/login_device.rs",
		OriginHint: "gateway.kugou.com /v2/get_dev（x-router: userinfoservice.kugou.com）",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			if _, ok := q.(*Query); !ok {
				return nil, apierr.New(apierr.KindInput, "login_device 查询类型不匹配")
			}
			return Execute(ctx, c, id)
		},
	})
}

// Query 无字段：当前设备由 identity.MID 判定，其余身份来自 apiutil.Identity。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// nowMilliseconds 对齐 request::unix_milliseconds；测试可替换成固定时钟。
var nowMilliseconds = func() uint64 { return uint64(time.Now().UnixMilli()) }

// Execute 对齐 login_device.rs:108-132：账号校验 → login_envelope → POST → Convert。
// 上游 client.request(path, Some("userinfoservice.kugou.com"), …) 用 x-router
// 指向目标服务（host 仍是网关），所以 Go 端用 Origin=Gateway + Router。
func Execute(ctx context.Context, client Client, id apiutil.Identity) ([]domain.LoginDevice, error) {
	if apiErr := requireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	timeMS := nowMilliseconds()
	pk, params, err := apiutil.LoginEnvelope(map[string]any{"token": id.Token}, timeMS)
	if err != nil {
		return nil, asTransportError(err)
	}
	body, err := json.Marshal(map[string]any{
		"plat":          1,
		"userid":        id.UserID,
		"clienttime_ms": timeMS,
		"pk":            pk,
		"params":        params,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/get_dev",
		Router: "userinfoservice.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{},
		Body:   body,
	})
	if err != nil {
		return nil, asTransportError(err)
	}
	devices, apiErr := Convert(raw, id.MID)
	if apiErr != nil {
		return nil, apiErr
	}
	return devices, nil
}

// requireAccount 对齐 util/user_protocol.rs:10-15：固定文案「请先登录」。
func requireAccount(id apiutil.Identity) *apierr.ApiError {
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return nil
}

// asTransportError 保留 ApiError（含 20018 登录过期），其余按传输失败处理。
func asTransportError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
