// Package playlist_tags 对应上游 crates/echo-api/src/module/playlist_tags.rs：
// 歌单分类标签。保留字符串 ID 与 provider 顺序；children 是分组下的子标签。
//
// wire 字段照抄上游 playlist_tags.rs:11-43，容错交给 jsonutil：
// 文本字段走 text 语义（数字→十进制文本、不可解析→空串），列表字段 null/{}→空 slice。
package playlist_tags

// wireGroup 对齐 playlist_tags.rs:20-32 的 Group（son 是子标签列表）。
type wireGroup struct {
	TagID    string    `json:"tag_id"`
	TagName  string    `json:"tag_name"`
	ParentID string    `json:"parent_id"`
	Sort     string    `json:"sort"`
	Son      []wireTag `json:"son"`
}

// wireTag 对齐 playlist_tags.rs:33-43 的 Tag。
type wireTag struct {
	TagID    string `json:"tag_id"`
	TagName  string `json:"tag_name"`
	ParentID string `json:"parent_id"`
	Sort     string `json:"sort"`
}
