// Package preferencekit 复刻上游 util/preference_protocol.rs：旧版偏好信封
// （token AES 加密 + 秒级字符串 clienttime 的 PKCS#1 v1.5 portrait），走
// request_grade（cloud+clear_defaults）传输。签名由端点自带。
package preferencekit

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"probe/apierr"
	"probe/apiutil"
)

// Client 是模式化传输的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// Send 对齐 preference_protocol.rs:15-75。fields=nil 表示读取。
func Send(ctx context.Context, client Client, id apiutil.Identity, fields map[string]string) ([]byte, *apierr.ApiError) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	now := uint64(time.Now().Unix())
	portrait, encrypted, err := apiutil.PreferenceEnvelope(id.Token, now)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	update := fields != nil
	bodyMap := map[string]any{
		"plat":   1,
		"userid": id.UserID,
		"p":      portrait,
		"params": encrypted,
	}
	if update {
		bodyMap["data"] = fields
	}
	body, merr := json.Marshal(bodyMap)
	if merr != nil {
		return nil, apierr.Encoding()
	}
	params := map[string]string{
		"appid":      "3116",
		"clientver":  "11440",
		"clienttime": strconv.FormatUint(now, 10),
		"mid":        id.MID,
		"dfid":       id.DFID,
		"uuid":       id.UUID,
	}
	params["signature"] = apiutil.SignatureAndroid(params, body)
	path := "/userpreferservice/v1/get_user_conf"
	ua := "Android15-1070-11440-201-0-get_user_conf-wifi"
	if update {
		path = "/userpreferservice/v1/update_user_conf"
		ua = "Android15-1070-11440-201-0-update_user_conf-wifi"
	}
	resp, rerr := client.RequestEndpointMode(ctx, id, apiutil.Endpoint{
		Origin:  apiutil.OriginGateway,
		Path:    path,
		Method:  "POST",
		Params:  params,
		Body:    body,
		Headers: map[string]string{"Content-Type": "application/json", "KG-Rec": "1", "KG-RC": "1", "User-Agent": ua},
	}, apiutil.ModeComment)
	if rerr != nil {
		return nil, apierr.Coerce(rerr)
	}
	return resp, nil
}
