// Package aifree 提供概念免费听（util/ai_free_listen.rs）共享的固定身份参数、
// 精确 body Android 签名与容错取值小工具；不注册 operation、不访问网络。
package aifree

import (
	"encoding/json"
	"strconv"
	"strings"

	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Body 对齐 util/ai_free_listen.rs:35-41 body：免费听分页请求体。
// source==1 走匿名列表（无 userid/apiver）；否则带 userid 与 apiver=2。
// page/pagesize 至少为 1（上游 page.max(1)/pagesize.max(1)）。
func Body(id apiutil.Identity, page, pagesize, source uint32) []byte {
	if page < 1 {
		page = 1
	}
	if pagesize < 1 {
		pagesize = 1
	}
	var body map[string]any
	if source == 1 {
		body = map[string]any{"page": page, "pagesize": pagesize, "source": 1}
	} else {
		body = map[string]any{
			"page": page, "pagesize": pagesize, "source": 2, "userid": id.UserID, "apiver": 2,
		}
	}
	encoded, _ := json.Marshal(body)
	return encoded
}

// Params 对齐 util/ai_free_listen.rs:params：固定 appid/clientver=11621 身份参数 +
// 对精确发送字节的 android 签名。签名先算后加，与上游一致。
func Params(id apiutil.Identity, body []byte, now int64) map[string]string {
	params := map[string]string{
		"dfid":       id.DFID,
		"mid":        id.MID,
		"uuid":       "-",
		"appid":      "3116",
		"clientver":  "11621",
		"clienttime": strconv.FormatInt(now, 10),
	}
	params["signature"] = apiutil.SignatureAndroid(params, body)
	return params
}

// Obj 把 IR 值当对象读，非对象返回空 map。
func Obj(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// Arr 把 IR 值当数组读，非数组返回空切片。
func Arr(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

// Text 对齐 response::text：数字/字符串容错成文本，缺失给空串。
func Text(v any) string {
	s, _ := jsonutil.Text(v)
	return s
}

// U64 / U32 对齐 response::optional：数字字符串精确解码，缺失/不可解析给 nil。
func U64(v any) *uint64 { return jsonutil.OptionalUint(v) }
func U32(v any) *uint32 { return jsonutil.OptionalUint32(v) }

// Parse 解析原始 JSON 字节为 IR。
func Parse(raw json.RawMessage) (any, error) {
	return jsonutil.Parse(raw)
}

// CoverURL 对齐 domain::cover_url：{size} 模板替换 240。
func CoverURL(template string) string {
	return strings.ReplaceAll(template, "{size}", "240")
}
