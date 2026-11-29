package comment_count

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：map<hash,count> → 按 hash 取 count。对齐 comment_count.rs:17-23。
func Convert(raw []byte, hash string) (*uint64, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	v, ok := w[hash]
	if !ok {
		return nil, nil
	}
	parsed, err := jsonutil.Parse(v)
	if err != nil {
		return nil, nil
	}
	n, valid := jsonutil.Unsigned(parsed)
	if !valid {
		return nil, nil
	}
	return &n, nil
}
