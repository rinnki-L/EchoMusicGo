package login_qr_key

import (
	"context"
	"net/http"

	"probe/api"
	"probe/apiutil"
	"probe/domain"
)

// opLoginQrKey 是本端点的 Operation 标识。api.Operation 常量由主代理统一补充，
// 这里用字面量转换 locally，避免改动 api/contract.go（主代理文件）。
const opLoginQrKey = api.OpLoginQrKey

func init() {
	api.Register(api.Entry{
		Op:         opLoginQrKey,
		SnakeName:  "login_qr_key",
		Upstream:   "module/login_qr_key.rs",
		OriginHint: "qr_login",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			return Execute(ctx, c, id)
		},
	})
}

// Query 对齐 module/login_qr_key.rs:execute：无入参。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足，测试注入假实现）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// qrcodeTxt 对齐 module/login_qr_key.rs:44-48。
const qrcodeTxt = "https://h5.kugou.com/apps/loginQRCode/html/index.html?appid=3116&"

// Execute 对齐 module/login_qr_key.rs:26-57：匿名快照 + GET /v2/qrcode。
// 注意 appid=1001≠默认 3116（契约 §1）。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*domain.QrLoginSession, error) {
	anonymous := id.Apply(apiutil.DeviceOnly)
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginQrLogin,
		Path:   "/v2/qrcode",
		Method: http.MethodGet,
		Params: map[string]string{
			"appid":      "1001",
			"type":       "1",
			"plat":       "4",
			"qrcode_txt": qrcodeTxt,
			"srcappid":   "2919",
		},
	}
	raw, err := client.RequestEndpoint(ctx, anonymous, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
