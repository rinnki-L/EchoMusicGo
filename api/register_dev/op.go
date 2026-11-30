// Package register_dev 实现设备注册端点（上游 module/register_dev.rs）。
//
// 它返回的 DFID 是后续所有真机请求的设备身份前提：没有注册过的 DFID，
// 端点只能共享临时身份（被服务端统一限流/封禁）。S0 验证底座先搬它。
package register_dev

import (
	"context"
	"net/http"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpRegisterDev,
		SnakeName:  "register_dev",
		Upstream:   "module/register_dev.rs",
		OriginHint: "userservice.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, _ any) (any, error) {
			return Execute(ctx, c, id)
		},
	})
}

// Query 无字段：注册只需要设备身份（apiutil.Identity），不接受调用方自造身份字段。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口，apiutil.Client 天然满足。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// newEnvelope 是测试缝：用例可用固定 seed 构造可解密的响应。
// 生产路径始终是 apiutil.NewRegistrationEnvelope（真随机 seed）。
var newEnvelope = apiutil.NewRegistrationEnvelope

// Execute 对齐 register_dev.rs:150-194：
// GUID 校验 → 匿名快照 → 设备画像 + AES/RSA 信封 → POST /risk/v3/r_register_dev → 解密 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*domain.RegisteredDevice, error) {
	if strings.TrimSpace(id.GUID) == "" {
		return nil, apierr.New(apierr.KindInput, "设备 GUID 无效")
	}
	anonymous := id.Apply(apiutil.DeviceOnly)

	envelope, err := newEnvelope(newDeviceProfile(anonymous.GUID))
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginRegistration,
		Path:   "/risk/v3/r_register_dev",
		Method: http.MethodPost,
		Params: map[string]string{
			"part":   "1",
			"platid": "1",
			"p":      envelope.Portrait,
		},
		Body: envelope.Base64Body(),
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"Accept":       "application/json, text/plain, */*",
			"kg-rc":        "1",
			"kg-thash":     "5d816a0",
			"kg-rec":       "1",
			"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
		},
	}
	raw, err := client.RequestEndpoint(ctx, anonymous, ep)
	if err != nil {
		return nil, err
	}
	// 传输层是加密二进制，与响应 MIME 标称无关（register_dev.rs:180-190）。
	plain, err := envelope.Decrypt(raw)
	if err != nil {
		return nil, apierr.New(apierr.KindDeviceRegistrationDecrypt, "无法解密设备服务返回的数据")
	}
	return Convert(plain)
}
