package barrage

import "probe/api/comment"

// Page / Comment / Category / HotWord 等弹幕 DTO 直接复用评论协议的同名
// 结构（上游 util/comment.rs 的 Page 被两处共享），避免复制整套容错逻辑。
type Page = comment.Page
type Comment = comment.Comment
type Category = comment.Category
type HotWord = comment.HotWord

// Acknowledgement 对齐 util/comment_write.rs:48-51：只表示平台已受理。
type Acknowledgement struct {
	Accepted bool `json:"accepted"`
}
