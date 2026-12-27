// Package youth 提供概念收藏/智能分类（util/youth_classify.rs、util/youth_history.rs）
// 共享的请求装配与信封解码；不注册 operation。
package youth

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// DiscoveryClient 是 youth 端点所需的传输（预签名参数原样发送、不注入默认身份）。
type DiscoveryClient interface {
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// RequireAccount 对齐 util/relation.rs:require_account。
func RequireAccount(id apiutil.Identity) error {
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return nil
}

// Common 对齐 util/youth_history.rs:common 的固定身份参数。
func Common(id apiutil.Identity, now int64) map[string]string {
	return map[string]string{
		"appid": "3116", "clientver": "11621", "clienttime": strconv.FormatInt(now, 10),
		"uuid": "-", "dfid": id.DFID, "mid": id.MID,
	}
}

// Send 对齐 util/youth_classify.rs:send：自定义 UA/KG-* 头；空 body 走 GET（带 clienttime/
// uuid 头，AudioExtend 再加 KG-TID:700），有 body 走 POST。params 已含签名，原样发送。
func Send(ctx context.Context, client DiscoveryClient, id apiutil.Identity, origin apiutil.Origin, path, tag, hash string, params map[string]string, body []byte) ([]byte, error) {
	headers := map[string]string{
		"User-Agent": "Android16-1070-11621-130-0-" + tag,
		"KG-THash":   hash,
		"KG-RC":      "1",
		"KG-Rec":     "1",
		"KG-RFB":     "0",
	}
	if id.UserID != 0 {
		headers["KG-FAKE"] = strconv.FormatUint(id.UserID, 10)
	}
	method := http.MethodGet
	if len(body) > 0 {
		method = http.MethodPost
		headers["Content-Type"] = "application/json;charset=utf-8"
	} else {
		headers["clienttime"] = strconv.FormatInt(time.Now().Unix(), 10)
		headers["uuid"] = "-"
		if origin == apiutil.OriginAudioExtend {
			headers["KG-TID"] = "700"
		}
	}
	ep := apiutil.Endpoint{Origin: origin, Path: path, Method: method, Params: params, Body: body, Headers: headers}
	return client.RequestDiscovery(ctx, id, ep)
}

// Post 对齐 util/youth_classify.rs:post：附带签名 common 参数、要求登录。
func Post(ctx context.Context, client DiscoveryClient, id apiutil.Identity, tag, hash string, body []byte, now int64) ([]byte, error) {
	if err := RequireAccount(id); err != nil {
		return nil, err
	}
	params := Common(id, now)
	params["signature"] = apiutil.SignatureAndroid(params, body)
	return Send(ctx, client, id, apiutil.OriginGateway, "/recentcollect/classification_youth/v1/"+tag, tag, hash, params, body)
}

// SignedQuery 对齐 util/youth_classify.rs:signed_query：appid/clientver + fields + signature，
// 返回 `k=v&…&signature=…`（field 值已是目标编码，不再二次转义）。
func SignedQuery(fields [][2]string) string {
	params := map[string]string{"appid": "3116", "clientver": "11621"}
	for _, f := range fields {
		params[f[0]] = f[1]
	}
	signature := apiutil.SignatureAndroid(params, nil)
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys)+1)
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	return strings.Join(parts, "&") + "&signature=" + signature
}

// ErrcodeData 对齐 util/youth_classify.rs:data：status/errcode 信封 + downgrade 检查。
func ErrcodeData(raw []byte) (any, error) {
	var w struct {
		Status  uint32          `json:"status"`
		Errcode int64           `json:"errcode"`
		Data    json.RawMessage `json:"data"`
	}
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.Errcode); failure != nil {
		return nil, failure
	}
	d, err := parse(w.Data)
	if err != nil {
		return nil, err
	}
	if _, ok := d.(map[string]any); ok {
		if down := jsonutil.OptionalInt(d.(map[string]any)["downgrade"]); down != nil && *down != 0 {
			return nil, apierr.New(apierr.KindBusiness, "智能分类暂不可用，请稍后重试")
		}
	}
	return d, nil
}

// HistoryData 对齐 util/youth_history.rs:data：status/error_code 信封。
func HistoryData(raw []byte) (any, error) {
	var w struct {
		Status    uint32          `json:"status"`
		ErrorCode int64           `json:"error_code"`
		Data      json.RawMessage `json:"data"`
	}
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	return parse(w.Data)
}

func parse(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	v, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	return v, nil
}

// ID 对齐 util/youth_classify.rs:id：字符串原样，数字转十进制字符串，其余 nil。
func ID(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	if u, ok := jsonutil.Unsigned(v); ok {
		s := strconv.FormatUint(u, 10)
		return &s
	}
	return nil
}

// Obj / Arr / Text / Number 是 IR 取值小工具。
func Obj(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func Arr(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

func Text(v any) string {
	s, _ := jsonutil.Text(v)
	return s
}

func Number(v any) *uint64 { return jsonutil.OptionalUint(v) }
