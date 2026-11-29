package login_token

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
	"probe/domain/jsonutil"
)

const opLoginToken = api.OpLoginToken

const loginHost = "login.user.kugou.com"

func init() {
	api.Register(api.Entry{
		Op:         opLoginToken,
		SnakeName:  "login_token",
		Upstream:   "module/login_token.rs",
		OriginHint: "gateway",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			return Execute(ctx, c, id)
		},
	})
}

// Query 对齐 module/login_token.rs:execute：无入参。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// nowMilliseconds 由调用方注入，Execute 内部使用系统时钟（协议要求），Convert 不碰时钟。
func nowMilliseconds() uint64 { return uint64(time.Now().UnixMilli()) }

// Execute 对齐 module/login_token.rs:62-113：
// 校验账号/设备身份 → AES 封装 p3/t1/t2 → POST /v5/login_by_token → 解密凭据 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*domain.AccountSession, error) {
	if id.UserID == 0 || id.Token == "" || id.GUID == "" || id.MAC == "" || id.DeviceName == "" {
		return nil, apierr.New(apierr.KindInput, "刷新登录需要完整账号与设备身份")
	}
	timeMS := nowMilliseconds()

	envelope, err := apiutil.LoginParameterEnvelope(map[string]any{}, timeMS)
	if err != nil {
		return nil, err
	}
	p3Plain, err := json.Marshal(map[string]any{"clienttime": timeMS / 1000, "token": id.Token})
	if err != nil {
		return nil, apierr.Encoding()
	}
	p3, err := apiutil.Aes256Hex(p3Plain, []byte(loginkit.LiteKey), []byte(loginkit.LiteIV))
	if err != nil {
		return nil, err
	}
	t1, t2, err := loginkit.TokenProofs(id, timeMS)
	if err != nil {
		return nil, err
	}
	body, err := buildBody(id, timeMS, envelope.PK, envelope.Params, p3, t1, t2)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Router:   loginHost,
		Path:   "/v5/login_by_token",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}

	// 与上游一致：从响应中取 secu_params，用本次信封 seed 解密凭据。
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	var dataObj any
	if err := jsonutil.Decode(env.Data, &dataObj); err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := dataObj.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	secu, _ := jsonutil.Text(obj["secu_params"])
	var credentials []byte
	if secu != "" {
		credentials, err = apiutil.DecryptCredentials(secu, envelope.Seed)
		if err != nil {
			return nil, apierr.Decode()
		}
	} else {
		credentials = []byte(`{"token":""}`)
	}
	return Convert(raw, credentials, id.UserID)
}

// buildBody 是纯函数（时间由参数注入），对齐 module/login_token.rs:92。
func buildBody(id apiutil.Identity, timeMS uint64, pk, params, p3, t1, t2 string) ([]byte, error) {
	bodyBytes, err := json.Marshal(map[string]any{
		"dfid":          id.DFID,
		"p3":            p3,
		"plat":          1,
		"t1":            t1,
		"t2":            t2,
		"t3":            "MCwwLDAsMCwwLDAsMCwwLDA=",
		"pk":            strings.ToLower(pk),
		"params":        params,
		"userid":        id.UserID,
		"clienttime_ms": timeMS,
		"dev":           id.DeviceName,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return bodyBytes, nil
}
