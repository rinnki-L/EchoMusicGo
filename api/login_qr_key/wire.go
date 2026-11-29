// Package login_qr_key 对应上游 crates/echo-api/src/module/login_qr_key.rs。
// wire 字段照抄上游响应，不按 Go 直觉改名；容错交给 jsonutil。
package login_qr_key

// wireSession 对齐 module/login_qr_key.rs:9-15（WireSession）。
// 上游用 response::scalar 解码，数字→精确文本；jsonutil 的 string 字段同样宽容。
type wireSession struct {
	QRCode    string `json:"qrcode"`
	QRCodeImg string `json:"qrcode_img"`
}
