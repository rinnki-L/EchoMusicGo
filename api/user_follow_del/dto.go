// Package user_follow_del 对应上游 crates/echo-api/src/module/user_follow_del.rs：
// 取消关注（POST /v1/unfollow，relationuser.kugou.com）。
package user_follow_del

// FollowChange 对齐 user_follow_del.rs:19-24。
type FollowChange struct {
	Following bool  `json:"following"`
	Mutual    *bool `json:"mutual"`
	Already   bool  `json:"already"`
}
