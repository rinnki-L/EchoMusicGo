package user_avatar_upload

// 上传响应转换，对齐 user_avatar_upload.rs:16-40。

import (
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// uploadWire 对齐 user_avatar_upload.rs:16-23（IsSuccess 标量、FileName 列表）。
type uploadWire struct {
	IsSuccess bool     `json:"IsSuccess"`
	FileName  []string `json:"FileName"`
}

// UploadedFile 对齐 user_avatar_upload.rs:28-39：
// 非成功 → business「头像上传失败」；只取 FileName 首个元素，空/缺失 → decode。
func UploadedFile(raw []byte) (string, *apierr.ApiError) {
	// 上游 serde_json::from_slice::<UploadWire> 要求根是对象；先用 IR 保住
	// 20018 全局拦截（request::decode）再做根类型与字段解码。
	var root any
	if err := apiutil.Decode(raw, &root); err != nil {
		if e, ok := err.(*apierr.ApiError); ok {
			return "", e
		}
		return "", apierr.Decode()
	}
	if _, ok := root.(map[string]any); !ok {
		return "", apierr.Decode()
	}
	var wire uploadWire
	if err := jsonutil.FromValue(root, &wire); err != nil {
		return "", apierr.Decode()
	}
	if !wire.IsSuccess {
		return "", apierr.New(apierr.KindBusiness, "头像上传失败")
	}
	// 上游 into_iter().next().filter(|s| !s.is_empty())：只看第一个元素。
	if len(wire.FileName) > 0 && wire.FileName[0] != "" {
		return wire.FileName[0], nil
	}
	return "", apierr.Decode()
}
