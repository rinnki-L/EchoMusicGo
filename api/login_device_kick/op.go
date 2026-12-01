// Package login_device_kick 对应上游 crates/echo-api/src/module/login_device_kick.rs：
// 用目标设备的身份与该设备的活跃时间显式登出一个已列出的会话（GET
// /loginservice/v1/dev_logout，DeviceLogout origin + Web 签名）。
// 目标设备指纹只用于请求参数，不进入 DTO、日志或界面文案。
package login_device_kick

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLoginDeviceKick,
		SnakeName:  "login_device_kick",
		Upstream:   "module/login_device_kick.rs",
		OriginHint: "gateway.kugou.com /loginservice/v1/dev_logout（Web 签名）",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login_device_kick 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 login_device_kick.rs:12-20（上游 deny_unknown_fields）。
type Query struct {
	TargetMID            string
	ActiveAtSeconds      uint64
	AppID                uint32
	ClientVersion        uint32
	TransportFingerprint string
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// nowMilliseconds 对齐 request::unix_milliseconds；测试可替换成固定时钟。
var nowMilliseconds = func() uint64 { return uint64(time.Now().UnixMilli()) }

// Execute 对齐 login_device_kick.rs:40-89：
// 账号校验 → 目标设备校验 → h5 token → GET 参数 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Acknowledgement, error) {
	if apiErr := requireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	if q.TargetMID == "" ||
		q.TargetMID == id.MID ||
		q.ActiveAtSeconds == 0 ||
		q.AppID == 0 ||
		q.ClientVersion == 0 {
		return nil, apierr.New(apierr.KindInput, "请选择可移除的其它登录设备")
	}
	token, err := apiutil.UserPortrait([]byte("moc.uoguk.59::" + id.Token))
	if err != nil {
		return nil, asTransportError(err)
	}
	fingerprint := q.TransportFingerprint
	if fingerprint == "" {
		fingerprint = "-"
	}
	params := map[string]string{
		"token":       "h5" + token,
		"clienttime":  strconv.FormatUint(nowMilliseconds(), 10),
		"srcappid":    "2919",
		"plat":        "1",
		"t_mid":       q.TargetMID,
		"t":           strconv.FormatUint(q.ActiveAtSeconds, 10),
		"t_appid":     strconv.FormatUint(uint64(q.AppID), 10),
		"t_clientver": strconv.FormatUint(uint64(q.ClientVersion), 10),
		"dfid":        fingerprint,
		"uuid":        "-",
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginDeviceLogout,
		Path:   "/loginservice/v1/dev_logout",
		Method: http.MethodGet,
		Params: params,
	})
	if err != nil {
		return nil, asTransportError(err)
	}
	ack, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return ack, nil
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
