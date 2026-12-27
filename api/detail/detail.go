// Package detail 提供详情类端点（artist/song 资料）共享的传输与 errcode 信封解码，
// 对齐上游 util/detail_protocol.rs：web POST 对精确发送字节签名，srcappid 仅 web 网关。
package detail

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Client 是详情端点所需的最小传输接口（apiutil.Client 满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Read 对齐 detail_protocol.rs:29-53：WebGateway 追加 srcappid=2919；post 非 nil 用 POST。
func Read(ctx context.Context, client Client, id apiutil.Identity, origin apiutil.Origin, path string, params map[string]string, post []byte) ([]byte, error) {
	if params == nil {
		params = map[string]string{}
	}
	if origin == apiutil.OriginWebGateway {
		params["srcappid"] = "2919"
	}
	method := http.MethodGet
	if post != nil {
		method = http.MethodPost
	}
	ep := apiutil.Endpoint{Origin: origin, Path: path, Method: method, Params: params, Body: post}
	return client.RequestEndpoint(ctx, id, ep)
}

// Data 对齐 detail_protocol.rs:55-85：解析 status/errcode/error_code 信封并返回 data IR。
// code 取 errcode（非 0）优先，否则 error_code；失败时若有 errmsg/error 文案则带上。
func Data(raw []byte) (any, error) {
	var w struct {
		Status    uint32          `json:"status"`
		Errcode   *int64          `json:"errcode"`
		ErrorCode *int64          `json:"error_code"`
		Errmsg    string          `json:"errmsg"`
		Error     string          `json:"error"`
		Data      json.RawMessage `json:"data"`
	}
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	code := int64(0)
	if w.Errcode != nil && *w.Errcode != 0 {
		code = *w.Errcode
	} else if w.ErrorCode != nil {
		code = *w.ErrorCode
	}
	if failure := apierr.Success(w.Status, code); failure != nil {
		if msg := firstNonEmpty(w.Errmsg, w.Error); msg != "" {
			failure.Message = msg
		}
		return nil, failure
	}
	if len(w.Data) == 0 {
		return nil, nil
	}
	return jsonutil.Parse(w.Data)
}

// Rows 对齐 detail_protocol.rs:85 rows：非数组返回空切片。
func Rows(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

// Obj 把 IR 值当对象读。
func Obj(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// Number 对齐 detail_protocol.rs:87 number：optional u64。
func Number(v any) *uint64 { return jsonutil.OptionalUint(v) }

// U32 是 optional u32。
func U32(v any) *uint32 { return jsonutil.OptionalUint32(v) }

// Text 对齐 detail_protocol.rs:90 text：数字/字符串容错成文本，缺失空串。
func Text(v any) string {
	s, _ := jsonutil.Text(v)
	return s
}

// Raw 把 IR 值重新序列化为 json.RawMessage（用于 provider_extension 保留原始节点）。
func Raw(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
