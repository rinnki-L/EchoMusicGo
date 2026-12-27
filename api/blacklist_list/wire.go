// Package blacklist_list 对应上游 crates/echo-api/src/module/blacklist_list.rs：
// 当前账号歌/歌手黑名单分页（v2/get_list_items）。同时承载 blacklist_protocol 的
// 共享发送 helper Send（供 api/blacklist 复用），避免第二处协议副本。
package blacklist_list

// Label 对齐 blacklist_list.rs:11-30：song / singer 两种资源类型。
type Label string

const (
	LabelSong   Label = "song"
	LabelSinger Label = "singer"
)

// Name 对齐 Label::name。
func (l Label) Name() string { return string(l) }

// Source 对齐 Label::source：song=3，singer=4。
func (l Label) Source() uint32 {
	if l == LabelSinger {
		return 4
	}
	return 3
}

type wireData struct {
	ResponseLabel any `json:"label"`
	Source        any `json:"source"`
	Page          any `json:"page"`
	PageSize      any `json:"pagesize"`
	Total         any `json:"total"`
	Items         any `json:"items"`
}
