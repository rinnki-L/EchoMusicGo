package user_cloud

import (
	"context"
	"strconv"

	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// McloudMode 对齐 request_mcloud = send_endpoint(cloud=true, clear_defaults=true)
// （request.rs:449-462）：playlist AES/RSA 协议，身份在 RSA portrait 里，
// query 不含 token/userid，也无 Android 签名。
var McloudMode = apiutil.RequestMode{Cloud: true, ClearDefaults: true}

// mcloudHeaders 对齐各 mcloud 请求固定的 5 个 header（user_cloud.rs:371-377）。
// content-type 由端点按需覆盖。
func mcloudHeaders() map[string]string {
	return map[string]string{
		"Content-Type": "application/json;charset=utf-8",
		"kg-rc":        "1",
		"kg-thash":     "5d816a0",
		"kg-rec":       "1",
		"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
	}
}

// TransportParams 对齐 user_cloud.rs:330-343：mcloudservice 的 query 参数。
// 账号 token/userid 只在 RSA portrait 里，这里绝不出现（test 钉住）。
func TransportParams(id apiutil.Identity, time uint64, portrait string) map[string]string {
	return map[string]string{
		"appid":      "3116",
		"clienttime": strconv.FormatUint(time, 10),
		"clientver":  "11440",
		"key":        cloudlist.KeyedTime(time),
		"mid":        id.MID,
		"p":          portrait,
	}
}

// mcloudClient 是 mcloud 传输的最小接口（apiutil.Client 天然满足）。
type mcloudClient interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// requestCloud 是各端点共用的 mcloud 加密请求封装：构造 PlaylistEnvelope、
// 发请求、解密。fallbackPlain=false 时解密失败直接报错（user_cloud.rs:381）；
// true 时解密失败但响应仍是合法 JSON 则按明文协议错误体处理
// （user_cloud_del.rs:100-110 / user_cloud_upload.rs:234-243）。
//
// 返回解密后的明文字节，交给各端点 convert。
func requestCloud(ctx context.Context, client mcloudClient, id apiutil.Identity, path string, body any, now uint64, headers map[string]string, fallbackPlain bool) ([]byte, *apierr.ApiError) {
	envelope, err := newEnvelope(body, id.UserID, id.Token)
	if err != nil {
		return nil, asAPIError(err)
	}
	ep := apiutil.Endpoint{
		Origin:  apiutil.OriginMcloud,
		Path:    path,
		Method:  "POST",
		Params:  TransportParams(id, now, upperASCII(envelope.Portrait)),
		Body:    envelope.Body,
		Headers: headers,
	}
	raw, rerr := client.RequestEndpointMode(ctx, id, ep, McloudMode)
	if rerr != nil {
		return nil, asAPIError(rerr)
	}
	if fallbackPlain {
		return DecryptOrPlain(envelope, raw)
	}
	plain, derr := envelope.Decrypt(raw)
	if derr != nil {
		return nil, asAPIError(derr)
	}
	return plain, nil
}

// DecryptOrPlain 对齐 user_cloud_del.rs:100-110 / user_cloud_upload.rs:234-243：
// 解密失败时若响应仍是合法 JSON，则按明文协议错误体处理；否则返回解密错误。
func DecryptOrPlain(envelope *apiutil.PlaylistEnvelope, response []byte) ([]byte, *apierr.ApiError) {
	plain, err := envelope.Decrypt(response)
	if err == nil {
		return plain, nil
	}
	if _, perr := jsonutil.Parse(response); perr == nil {
		return response, nil
	}
	return nil, apierr.Decode()
}

// Remaining 返回 obj 中未列入 consumed 的键（浅拷贝引用原值），对应
// #[serde(flatten)] 捕获 provider 扩展字段；无剩余键返回 nil。
func Remaining(obj map[string]any, consumed ...string) map[string]any {
	if obj == nil {
		return nil
	}
	skip := make(map[string]struct{}, len(consumed))
	for _, key := range consumed {
		skip[key] = struct{}{}
	}
	out := make(map[string]any, len(obj))
	for key, value := range obj {
		if _, drop := skip[key]; drop {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func upperASCII(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}

// asAPIError 把任意 error 收敛为 *apierr.ApiError（保留已类型化的错误）。
func asAPIError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
