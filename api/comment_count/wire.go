// Package comment_count 对应上游 module/comment_count.rs（评论数）。
package comment_count

import "encoding/json"

// 响应是 map<hash, count>（无信封），按 hash 取值。
type wire map[string]json.RawMessage
