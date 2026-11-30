package video_barrage

import "probe/api/barrage"

// Convert 对齐 util/comment.rs:343-373（弹幕列表复用评论 Page）。
func Convert(raw []byte) (*Page, error) { return barrage.Convert(raw) }
