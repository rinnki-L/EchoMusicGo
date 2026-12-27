package song_climax

// 解码逐行对齐 module/song_climax.rs 的 convert 与 Milliseconds 类型。

import (
	"encoding/json"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → 高潮段列表。对齐 convert(bytes)。
// 只判 status != 1 → business(error_code)（error_code 非零但 status==1 仍成功）。
func Convert(raw []byte) ([]ClimaxSegment, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if w.Status != 1 {
		return nil, apierr.Business(w.ErrorCode)
	}
	segments := make([]ClimaxSegment, 0, len(w.Data))
	for _, item := range w.Data {
		start := milliseconds(item.StartTime)
		end := milliseconds(item.EndTime)
		// 三段全空（如未知 hash 的 [{}]）时丢弃该条。
		if start != nil || end != nil || item.Hash != nil {
			segments = append(segments, ClimaxSegment{StartMS: start, EndMS: end, Hash: item.Hash})
		}
	}
	return segments, nil
}

// milliseconds 对齐 song_climax.rs:33-41 的 Milliseconds::try_from：
// 字符串按 u64::from_str（十进制，允许前导 '+'）；数字走 exact_unsigned；其余 nil。
func milliseconds(raw json.RawMessage) *uint64 {
	if len(raw) == 0 {
		return nil
	}
	ir, err := jsonutil.Parse(raw)
	if err != nil {
		return nil
	}
	switch v := ir.(type) {
	case string:
		n, err := strconv.ParseUint(strings.TrimPrefix(v, "+"), 10, 64)
		if err != nil {
			return nil
		}
		return &n
	case json.Number:
		if n, ok := jsonutil.ExactUnsigned(v); ok {
			return &n
		}
		return nil
	default:
		return nil
	}
}
