package song_climax

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → []ClimaxSegment。对齐 song_climax.rs:56-74。
func Convert(raw []byte) ([]ClimaxSegment, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if w.Status != 1 {
		return nil, apierr.Business(w.ErrorCode)
	}
	out := make([]ClimaxSegment, 0, len(w.Data))
	for _, it := range w.Data {
		seg := ClimaxSegment{Hash: it.Hash}
		if len(it.StartTime) > 0 {
			if v, ok := decodeMS(it.StartTime); ok {
				seg.StartMS = &v
			}
		}
		if len(it.EndTime) > 0 {
			if v, ok := decodeMS(it.EndTime); ok {
				seg.EndMS = &v
			}
		}
		if seg.StartMS != nil || seg.EndMS != nil || seg.Hash != nil {
			out = append(out, seg)
		}
	}
	return out, nil
}

// decodeMS 接受十进制数字字符串或精确数字（上游 Milliseconds TryFrom）。
func decodeMS(raw []byte) (uint64, bool) {
	v, err := jsonutil.Parse(raw)
	if err != nil {
		return 0, false
	}
	return jsonutil.Unsigned(v)
}
