// Package user_follow_add 对应上游 crates/echo-api/src/module/user_follow_add.rs：
// 关注用户（POST /v2/follow，relation.user.kugou.com）。返回关注结果 DTO。
package user_follow_add

// FollowChange 对齐 user_follow_add.rs:19-24：关注动作结果。
type FollowChange struct {
	Following bool  `json:"following"`
	Mutual    *bool `json:"mutual"`
	Already   bool  `json:"already"`
}
