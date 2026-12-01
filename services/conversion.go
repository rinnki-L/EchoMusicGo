package services

// 简繁转换服务：包装 internal/opencc 纯 Go 引擎，供设置页与界面使用。
//
// 对应上游 crates/echo-opencc。profile 为空表示关闭。转换是纯函数，无网络/凭证。

import "probe/internal/opencc"

// ConvertProfileOff 是「关闭」的 profile 值。
const ConvertProfileOff = ""

// NormalizeConvertProfile 把任意输入收敛到受支持的 profile；未知值回落关闭。
func NormalizeConvertProfile(profile string) string {
	for _, p := range opencc.Profiles() {
		if p == profile {
			return p
		}
	}
	return ConvertProfileOff
}

// ConvertProfiles 返回受支持的 profile（不含关闭）。
func ConvertProfiles() []string { return opencc.Profiles() }

// ConvertText 按 profile 转换文本；profile 为空或出错时原样返回（不让转换失败阻断歌词显示）。
func ConvertText(text, profile string) string {
	out, err := opencc.Convert(text, NormalizeConvertProfile(profile))
	if err != nil {
		return text
	}
	return out
}
