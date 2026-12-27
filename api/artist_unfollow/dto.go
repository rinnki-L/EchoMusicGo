// Package artist_unfollow 对应上游 crates/echo-api/src/module/artist_unfollow.rs：
// 取关歌手（POST /followservice/v3/unfollow_singer）。
package artist_unfollow

// FollowState 对齐 artist_unfollow.rs:32-40。
type FollowState struct {
	Following bool `json:"following"`
}
