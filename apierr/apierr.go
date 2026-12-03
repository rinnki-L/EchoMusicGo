// Package apierr 是共享错误模型，对齐 EchoMusicNext crates/echo-api/src/error.rs。
//
// 纪律（error.rs:39）：错误绝不嵌入 reqwest 错误/URL——签名 query 可能含凭证；
// token、签名参数同理。Error() 的输出只包含 kind、code、message。
package apierr

import (
	"fmt"
	"strings"
)

// ApiError 的 kind 全量取值（上游 grep 实测，契约 §2）。
const (
	KindAuthentication               = "authentication"
	KindBusiness                     = "business"
	KindCancelled                    = "cancelled"
	KindChallenge                    = "challenge"
	KindClock                        = "clock"
	KindDecode                       = "decode"
	KindDeviceRegistrationDecrypt    = "device_registration_decrypt"
	KindDeviceRegistrationUnassigned = "device_registration_unassigned"
	KindHTTP                         = "http"
	KindInput                        = "input"
	KindInternal                     = "internal"
	KindLimit                        = "limit"
	KindNumericOverflow              = "numeric_overflow"
	KindProvider                     = "provider"
	KindResourceLimit                = "resource_limit"
	KindTransport                    = "transport"
	KindUnsupported                  = "unsupported"
)

// Transport 失败类别（util/request.rs:171-186），只做安全的诊断分类，
// 不携带 URL 或响应体。前缀 Class 与工厂函数区分。
const (
	ClassTimeout  = "timeout"
	ClassConnect  = "connect"
	ClassBody     = "body"
	ClassDecode   = "decode"
	ClassRequest  = "request"
	ClassRedirect = "redirect"
	ClassBuilder  = "builder"
	ClassOther    = "other"
)

// 上游全局错误码（util/request.rs:920-940、util/verification.rs:27）。
const (
	CodeLoginExpired       int64 = 20018
	CodeVerificationNeeded int64 = 20028
)

// Challenge 对齐 util/verification.rs:6-10：传输层验证挑战元数据，
// 只有 event id（事件 id 优先级 ssaCode → ssa-code header → data.event_id）。
type Challenge struct {
	EventID string `json:"event_id"`
}

// RequestDiagnostics 对齐 error.rs:6-18：仅固定标签与计数器。
// 默认失败记录绝不包含错误字符串、地址、header 或响应内容。
type RequestDiagnostics struct {
	Phase         string  `json:"phase"`
	ElapsedMS     uint64  `json:"elapsed_ms"`
	HTTPStatus    *uint16 `json:"http_status,omitempty"`
	ReceivedBytes int     `json:"received_bytes"`
	IOKind        *string `json:"io_kind,omitempty"`
	ServiceStatus *uint32 `json:"service_status,omitempty"`
	Quality       *string `json:"quality,omitempty"`
}

// ApiError 对齐 error.rs:40-57：不是 enum，而是单一 struct 用 Kind 判别。
type ApiError struct {
	Kind              string              `json:"kind"`
	Code              *int64              `json:"code,omitempty"`
	RetryAfterSeconds *uint64             `json:"retry_after_seconds,omitempty"`
	Message           string              `json:"message"`
	Challenge         *Challenge          `json:"challenge,omitempty"`
	Transport         *string             `json:"transport,omitempty"`
	Diagnostics       *RequestDiagnostics `json:"diagnostics,omitempty"`
	// ResponseDetails 是失败逻辑调用中已脱敏、有界的请求/响应分段。
	ResponseDetails []any `json:"response_details,omitempty"`
}

// Error 实现 error 接口。只输出 kind/code/message，绝不输出 URL、token、
// 签名参数（error.rs:39 硬约束；Debug 语义对齐 error.rs:59-66 只含 kind+code）。
func (e *ApiError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Code != nil {
		return fmt.Sprintf("%s(%d): %s", e.Kind, *e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Kind, e.Message)
}

// New 通用构造（error.rs:68-80）。
func New(kind, message string) *ApiError {
	return &ApiError{Kind: kind, Message: message}
}

// Business 对齐 error.rs:81-87：保持通用失败文案中性，调用方可补充动作语境。
func Business(code int64) *ApiError {
	return &ApiError{Kind: KindBusiness, Code: &code, Message: "请求失败"}
}

// Decode 对齐 error.rs:88-90。
func Decode() *ApiError {
	return New(KindDecode, "无法解码接口返回的数据")
}

// Coerce 把任意 error 归一为 *ApiError：已是 *ApiError 的原样返回，否则按
// 传输层失败处理（fallback 文案「网络请求失败」）。多个端点包里曾经各自
// 复制这一小段逻辑（asApiError / asAPIError / asTransportError），统一到
// 这里，行为逐字不变。
func Coerce(err error) *ApiError {
	if e, ok := err.(*ApiError); ok {
		return e
	}
	return New(KindTransport, "网络请求失败")
}

// CoerceDecode 同 Coerce，但非 *ApiError 时归为解码错误——对齐各端点包里
// 原 asDecodeError 的 fallback：apierr.Decode()。
func CoerceDecode(err error) *ApiError {
	if e, ok := err.(*ApiError); ok {
		return e
	}
	return Decode()
}

// ResourceLimit 对齐 error.rs:91-93。
func ResourceLimit() *ApiError {
	return New(KindResourceLimit, "接口资源超过解码内存预算")
}

// Encoding 对齐 error.rs:94-96（kind=internal）。
func Encoding() *ApiError {
	return New(KindInternal, "无法编码接口请求数据")
}

// NumericOverflow 对齐 error.rs:97-99。
func NumericOverflow() *ApiError {
	return New(KindNumericOverflow, "接口数值超出目标单位可表示范围")
}

// Authentication 对齐 error.rs:100-105。
func Authentication(code int64) *ApiError {
	return &ApiError{Kind: KindAuthentication, Code: &code, Message: "账号认证无效，请重新登录"}
}

// ChallengeError 对齐 error.rs:106-111（Go 无法与 Challenge 类型同名，故为
// ChallengeError；header 是事件标识而非业务 code，不暗示任何数值）。
func ChallengeError(challenge Challenge) *ApiError {
	return &ApiError{Kind: KindChallenge, Challenge: &challenge, Message: "需要完成账号安全验证"}
}

// Transport 构造传输层失败（对齐 util/request.rs transport_error 的非超时分支：
// class 由调用方按 net 错误分类，fallback 是中性文案）。kind 只接受
// Transport* 常量取值。
func Transport(kind, fallback string) *ApiError {
	e := New(KindTransport, fallback)
	e.Transport = &kind
	return e
}

// TransportTimeout 对齐 request.rs:167-172：超时分支固定文案与类别。
func TransportTimeout() *ApiError {
	e := New(KindTransport, "网络请求超时")
	e.Transport = strPtr(ClassTimeout)
	return e
}

// WithDiagnostics 附加诊断（error.rs:112-115）。
func (e *ApiError) WithDiagnostics(diagnostics RequestDiagnostics) *ApiError {
	if e == nil {
		return e
	}
	e.Diagnostics = &diagnostics
	return e
}

// AtServiceResponse 对齐 error.rs:116-125：service 响应层失败，记录
// phase + service_status + 字节数。
func (e *ApiError) AtServiceResponse(phase string, status uint32, receivedBytes int) *ApiError {
	if e == nil {
		return e
	}
	e.Diagnostics = &RequestDiagnostics{
		Phase:         phase,
		ReceivedBytes: receivedBytes,
		ServiceStatus: &status,
	}
	return e
}

// Success 判定业务成功：status==1 && code==0，否则返回 business(code)
// （util/request.rs:1032-1038）。成功时返回 nil。
func Success(status uint32, code int64) *ApiError {
	if status == 1 && code == 0 {
		return nil
	}
	return Business(code)
}

// IsLoginExpired 判定登录过期：code==20018 或消息含「登录已过期」
// （util/request.rs:894-896, 920-940）。code 来自响应体 error_code 的
// 精确解码，message 来自 msg 字段；由调用方（apiutil）扫描响应体后传入。
func IsLoginExpired(code int64, message string) bool {
	return code == CodeLoginExpired || strings.Contains(message, "登录已过期")
}

func strPtr(s string) *string { return &s }
