// Package blacklist 对应上游 crates/echo-api/src/module/blacklist.rs：
// 歌/歌手黑名单增删（v1/edit_list_items），复用 blacklist_list 的 Send 协议与 Label。
package blacklist

// Acknowledgement 对齐 blacklist.rs:26-29：只表示已受理。
type Acknowledgement struct {
	Updated bool `json:"updated"`
}
