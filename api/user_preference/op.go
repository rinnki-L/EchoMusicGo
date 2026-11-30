// Package user_preference 对应上游 crates/echo-api/src/module/user_preference.rs：
// 当前账号 get_user_conf 原始样本。六个 UI 字段都是字符串（含 JSON 编码的权重），
// 未知 ID 与无法解析的编码原样保留，绝不把不可编辑的远端值变成空选择
// （user_preference.rs:1-3）。
package user_preference

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserPreference,
		SnakeName:  "user_preference",
		Upstream:   "module/user_preference.rs",
		OriginHint: "gateway.kugou.com /userpreferservice/v1/get_user_conf",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, _ any) (any, error) {
			// api.Client 只暴露 RequestEndpoint；偏好协议需要 RequestEndpointMode。
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_preference 缺少模式化传输能力")
			}
			return Execute(ctx, client, id)
		},
	})
}

// Query 无字段：身份来自 apiutil.Identity。
type Query struct{}

// Client 需要 request_grade 式模式化传输（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// requestGrade 对齐 request_grade = send_endpoint(cloud=true, clear_defaults=true)
// （request.rs:439-448）：身份在加密体里，query 不含 token/userid，也无 Android 签名
// （签名由 preference_protocol 自己写入 params）。
var requestGrade = apiutil.RequestMode{Cloud: true, ClearDefaults: true}

// nowSeconds 对齐 request::unix_seconds：秒级时钟，测试可替换。
var nowSeconds = func() uint64 { return uint64(time.Now().Unix()) }

// Send 对齐 util/preference_protocol.rs:13-67：token 加密 + 秒级 PKCS#1 v1.5
// portrait；fields 为 nil 表示读取，非 nil 为差分更新。
// 它是 user_preference 与 user_preference_update 共用的传输段。
func Send(ctx context.Context, client Client, id apiutil.Identity, fields map[string]string) ([]byte, *apierr.ApiError) {
	if apiErr := requireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	time := nowSeconds()
	portrait, encrypted, err := apiutil.PreferenceEnvelope(id.Token, time)
	if err != nil {
		return nil, asApiError(err)
	}
	update := fields != nil
	body := map[string]any{
		"plat":   1,
		"userid": id.UserID,
		"p":      portrait,
		"params": encrypted,
	}
	if update {
		body["data"] = fields
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, apierr.Encoding()
	}
	params := map[string]string{
		"appid":      "3116",
		"clientver":  "11440",
		"clienttime": strconv.FormatUint(time, 10),
		"mid":        id.MID,
		"dfid":       id.DFID,
		"uuid":       id.UUID,
	}
	// 上游 insert("signature", signature::android(&params, &body))（preference_protocol.rs:36）。
	params["signature"] = apiutil.SignatureAndroid(params, encoded)

	userAgent := "Android15-1070-11440-201-0-get_user_conf-wifi"
	path := "/userpreferservice/v1/get_user_conf"
	if update {
		path = "/userpreferservice/v1/update_user_conf"
		userAgent = "Android15-1070-11440-201-0-update_user_conf-wifi"
	}
	raw, err := client.RequestEndpointMode(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   path,
		Method: http.MethodPost,
		Params: params,
		Body:   encoded,
		Headers: map[string]string{
			"Content-Type": "application/json",
			"KG-Rec":       "1",
			"KG-RC":        "1",
			"User-Agent":   userAgent,
		},
	}, requestGrade)
	if err != nil {
		return nil, asApiError(err)
	}
	return raw, nil
}

// Execute 对齐 user_preference.rs:79-82：读取 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*Preferences, error) {
	raw, apiErr := Send(ctx, client, id, nil)
	if apiErr != nil {
		return nil, apiErr
	}
	preferences, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return preferences, nil
}

// requireAccount 对齐 util/user_protocol.rs:10-15：固定文案「请先登录」。
func requireAccount(id apiutil.Identity) *apierr.ApiError {
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return nil
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
