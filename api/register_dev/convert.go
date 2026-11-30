package register_dev

import (
	"bytes"
	"encoding/json"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：解密后的原始响应 → 稳定 DTO。
// 对齐 register_dev.rs:13-31：未分配身份必须保持失败，不能被当成通用解码错误。
func Convert(raw []byte) (*domain.RegisteredDevice, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	// data 为空数组或缺 dfid 键：设备服务明确没有分配身份。
	if unassigned(env.Data) {
		return nil, apierr.New(apierr.KindDeviceRegistrationUnassigned, "设备服务未返回设备身份")
	}
	// WireDevice 是 struct：上游 deserialize_struct 只接受对象，其他形状一律 decode。
	if !isObject(env.Data) {
		return nil, apierr.Decode()
	}
	var device wireDevice
	if err := jsonutil.Decode(env.Data, &device); err != nil {
		return nil, apierr.Decode()
	}
	if device.DFID == "" || device.DFID == "-" || len(device.DFID) > 512 {
		return nil, apierr.New(apierr.KindAuthentication, "服务未返回有效登录凭证")
	}
	return &domain.RegisteredDevice{DFID: device.DFID}, nil
}

// isObject 判定 data 是否为 JSON 对象（对齐 deserialize_map 的严格形状）。
func isObject(data json.RawMessage) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

// unassigned 判定 register_dev.rs:17-25 的两种"未分配"形状：
// data 是空数组，或 data 是对象但没有 dfid 键。其他形状交给解码器判错。
func unassigned(data json.RawMessage) bool {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return false
	}
	switch trimmed[0] {
	case '[':
		var items []json.RawMessage
		return json.Unmarshal(trimmed, &items) == nil && len(items) == 0
	case '{':
		var object map[string]json.RawMessage
		if json.Unmarshal(trimmed, &object) != nil {
			return false
		}
		if _, ok := object["dfid"]; ok {
			return false
		}
		return true
	}
	return false
}
