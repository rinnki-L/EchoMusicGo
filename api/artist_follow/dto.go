// Package artist_follow 对应上游 crates/echo-api/src/module/artist_follow.rs：
// 关注歌手（POST /followservice/v3/follow_singer）。
package artist_follow

// FollowState 对齐 artist_follow.rs:32-40：成功只表达 following 结果。
type FollowState struct {
	Following bool `json:"following"`
}
