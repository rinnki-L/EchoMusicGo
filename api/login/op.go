package login

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"probe/api"
	"probe/api/loginkit"
	"probe/apiutil"
	"probe/apierr"
	"probe/domain"
)

const opLogin = api.OpLogin

const loginHost = "login.user.kugou.com"

func init() {
	api.Register(api.Entry{
		Op:         opLogin,
		SnakeName:  "login",
		Upstream:   "module/login.rs",
		OriginHint: "gateway",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 module/login.rs:14-20（deny_unknown_fields）。
// 敏感字段不实现 String/Serialize，避免日志误打。
type Query struct {
	Username string
	Password string
	Code     string
}

func (q Query) String() string { return "login.Query{redacted}" }

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

func nowMilliseconds() uint64 { return uint64(time.Now().UnixMilli()) }

// Execute 对齐 module/login.rs:136-187：
// 校验 → 匿名快照 → 信封 + T1/T2/T3 → POST /v9/login_by_pwd。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.LoginAuthorization, error) {
	if strings.TrimSpace(q.Username) == "" || len(q.Username) > 256 ||
		q.Password == "" || len(q.Password) > 256 || len(q.Code) > 128 || id.DeviceName == "" {
		return nil, apierr.New(apierr.KindInput, "账号、密码或设备参数无效")
	}
	anonymous := id.Apply(apiutil.DeviceOnly)
	timeMS := nowMilliseconds()
	envelope, err := apiutil.LoginParameterEnvelope(map[string]any{
		"pwd":           q.Password,
		"code":          q.Code,
		"clienttime_ms": timeMS,
	}, timeMS)
	if err != nil {
		return nil, err
	}
	body, err := buildBody(anonymous, q, timeMS, envelope)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Router:   loginHost,
		Path:   "/v9/login_by_pwd",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, anonymous, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw, envelope.Seed)
}

// buildBody 是纯函数（时间由参数注入），对齐 module/login.rs:169-173。
func buildBody(id apiutil.Identity, q Query, timeMS uint64, envelope *apiutil.ParameterEnvelope) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"plat":          1,
		"support_multi": 1,
		"clienttime_ms": timeMS,
		"t1":            T1,
		"t2":            T2,
		"t3":            loginkit.T3,
		"dev":           id.DeviceName,
		"username":      q.Username,
		"params":        envelope.Params,
		"pk":            envelope.PK,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// 固定协议 proof 常量（非账号刷新字段 t1），对齐 module/login.rs:189-191。
const (
	T1 = "562a6f12a6e803453647d16a08f5f0c2ff7eee692cba2ab74cc4c8ab47fc467561a7c6b586ce7dc46a63613b246737c03a1dc8f8d162d8ce1d2c71893d19f1d4b797685a4c6d3d81341cbde65e488c4829a9b4d42ef2df470eb102979fa5adcdd9b4eecfea8b909ff7599abeb49867640f10c3c70fc444effca9d15db44a9a6c907731e2bb0f22cd9b3536380169995693e5f0e2424e3378097d3813186e3fe96bbe7023808a0981b4e2b6135a76faac"
	T2 = "31c4daf4cf480169ccea1cb7d4a209295865a9d2b788510301694db229b87807469ea0d41b4d4b9173c2151da7294aeebfc9738df154bbdf11a4e117bb5dff6a3af8ce5ce333e681c1f29a44038f27567d58992eb81283e080778ac77db1400fdf49b7cf7e26be2e5af4da7830cc3be4"
)
