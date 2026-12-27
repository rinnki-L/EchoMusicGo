package blacklist

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 blacklist.rs:31-35：AckEnvelope 成功即 updated=true。
func Convert(raw []byte) (*Acknowledgement, *apierr.ApiError) {
	var w jsonutil.AckEnvelope
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	return &Acknowledgement{Updated: true}, nil
}

// jsonString 对齐 serde_json::to_string：紧凑 JSON 字符串（无多余空白）。
func jsonString(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", apierr.Encoding()
	}
	return string(b), nil
}
