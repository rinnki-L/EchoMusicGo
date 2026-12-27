// Package login 对应上游 crates/echo-api/src/module/login.rs：
// 账号密码登录（POST /v9/login_by_pwd，x-router 指向 login.user.kugou.com）。
// 成功回包里的 secu_params 用本次登录信封的 seed 解密；错误文案只允许取
// data/error/message/msg 里的有界纯文本，绝不回显加密凭据。
package login

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"probe/api"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

const (
	opLogin   = api.OpLogin
	loginHost = "login.user.kugou.com"
)

func init() {
	api.Register(api.Entry{
		Op:         opLogin,
		SnakeName:  "login",
		Upstream:   "module/login.rs",
		OriginHint: "gateway /v9/login_by_pwd（x-router: login.user.kugou.com）",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login 查询类型不匹配")
			}
			dto, err := Execute(ctx, c, id, *query)
			if err != nil {
				return nil, err
			}
			return dto, nil
		},
	})
}

// Query 对齐 module/login.rs:9-16（deny_unknown_fields）。
// Password 是敏感输入：不实现 String/日志输出，错误里也不回显。
type Query struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// nowMilliseconds 对齐 request::unix_milliseconds；测试可替换成固定时钟。
var nowMilliseconds = func() uint64 { return uint64(time.Now().UnixMilli()) }

// Execute 对齐 module/login.rs:134-183：
// 校验入参 → 匿名设备身份 → AES 参数信封 → POST /v9/login_by_pwd → 解密凭据。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.LoginAuthorization, error) {
	if strings.TrimSpace(q.Username) == "" || len(q.Username) > 256 ||
		q.Password == "" || len(q.Password) > 256 ||
		len(q.Code) > 128 || id.DeviceName == "" {
		return nil, apierr.New(apierr.KindInput, "账号、密码或设备参数无效")
	}
	// 登录绝不继承其他账号的凭证（包括直接调用的 Rust/FFI 场景）。
	anonymous := id.Apply(apiutil.DeviceOnly)
	timestamp := nowMilliseconds()
	envelope, err := apiutil.LoginParameterEnvelope(map[string]any{
		"pwd":           q.Password,
		"code":          q.Code,
		"clienttime_ms": timestamp,
	}, timestamp)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	body, err := json.Marshal(map[string]any{
		"plat":          1,
		"support_multi": 1,
		"clienttime_ms": timestamp,
		"t1":            proofT1,
		"t2":            proofT2,
		"t3":            loginkit.T3,
		"dev":           anonymous.DeviceName,
		"username":      q.Username,
		"params":        envelope.Params,
		"pk":            envelope.PK,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, reqErr := client.RequestEndpoint(ctx, anonymous, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Router: loginHost,
		Path:   "/v9/login_by_pwd",
		Method: http.MethodPost,
		Body:   body,
	})
	if reqErr != nil {
		return nil, apierr.Coerce(reqErr)
	}
	return Convert(raw, envelope.Seed)
}

// proofT1 / proofT2 是固定协议 proof 常量（module/login.rs:185-190），
// 不是账号刷新字段 t1。逐字节保留上游常量。
const proofT1 = "562a6f12a6e803453647d16a08f5f0c2ff7eee692cba2ab74cc4c8ab47fc467561a7c6b586ce7dc46a63613b246737c03a1dc8f8d162d8ce1d2c71893d19f1d4b797685a4c6d3d81341cbde65e488c4829a9b4d42ef2df470eb102979fa5adcdd9b4eecfea8b909ff7599abeb49867640f10c3c70fc444effca9d15db44a9a6c907731e2bb0f22cd9b3536380169995693e5f0e2424e3378097d3813186e3fe96bbe7023808a0981b4e2b6135a76faac"

const proofT2 = "31c4daf4cf480169ccea1cb7d4a209295865a9d2b788510301694db229b87807469ea0d41b4d4b9173c2151da7294aeebfc9738df154bbdf11a4e117bb5dff6a3af8ce5ce333e681c1f29a44038f27567d58992eb81283e080778ac77db1400fdf49b7cf7e26be2e5af4da7830cc3be4"
