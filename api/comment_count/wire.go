package comment_count

import "encoding/json"

// 响应是 map<hash, count>（无信封），按 hash 取值。
type wire map[string]json.RawMessage
