// Package userkit 承载用户域端点共享的纯函数 helper（不注册 operation）。
package userkit

import "strings"

// IdentityLabels 对齐上游 module/user_info.rs:32-41 的 identity_labels：
// 按 ,，、;；\n 切分，trim 后丢弃空串并去重保序。
// user_detail 与 user_info 共用（上游 user_detail 经 user_info::identity_labels 调用）。
func IdentityLabels(text string) []string {
	labels := make([]string, 0)
	for _, part := range strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case ',', '，', '、', ';', '；', '\n':
			return true
		}
		return false
	}) {
		label := strings.TrimSpace(part)
		if label == "" {
			continue
		}
		seen := false
		for _, existing := range labels {
			if existing == label {
				seen = true
				break
			}
		}
		if !seen {
			labels = append(labels, label)
		}
	}
	return labels
}
