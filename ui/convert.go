package ui

// 简繁转换的界面支持：设置区选择 profile + 歌词显示时按 profile 转换。
// 引擎在 internal/opencc（纯 Go，内置 OpenCC 词典）；转换失败原样显示。

import (
	"probe/internal/opencc"
)

// convertProfiles 与 convertLabels 一一对应，索引 0 = 关闭。
var (
	convertProfiles = []string{"", "s2t", "t2s", "s2tw", "s2hk", "s2t-variants"}
	convertLabels   = []string{"关闭", "简→繁", "繁→简", "简→台繁", "简→港繁", "简→繁·异"}
)

func normalizeConvertProfile(p string) string {
	for _, v := range opencc.Profiles() {
		if v == p {
			return p
		}
	}
	return ""
}

func convertIndex(p string) int {
	p = normalizeConvertProfile(p)
	for i, v := range convertProfiles {
		if v == p {
			return i
		}
	}
	return 0
}

func convertLabel(p string) string { return convertLabels[convertIndex(p)] }

// convertText 按当前 profile 转换文本；关闭或出错时原样返回。
func (s *Shell) convertText(text string) string {
	if s.convertProfile == "" {
		return text
	}
	out, err := opencc.Convert(text, s.convertProfile)
	if err != nil {
		return text
	}
	return out
}

// chooseConvertPick 应用并保存所选 profile。
func (s *Shell) chooseConvertPick(pick int) {
	if pick < 0 || pick >= len(convertProfiles) {
		pick = 0
	}
	p := convertProfiles[pick]
	s.convertPick = pick
	if p == s.convertProfile {
		return
	}
	s.convertProfile = p
	if s.deps.SetConvertProfile != nil {
		if err := s.deps.SetConvertProfile(p); err != nil {
			s.notice = "保存简繁转换设置失败：" + briefReason(err)
			s.refresh()
			return
		}
	}
	s.notice = "简繁转换：" + convertLabel(p)
	s.refresh()
}
