package favorite_count

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：响应 → []Count。对齐 favorite_count.rs:37-45。
func Convert(raw []byte) ([]Count, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.Errcode); failure != nil {
		return nil, failure
	}
	out := make([]Count, 0, len(w.Data.List))
	for _, c := range w.Data.List {
		out = append(out, Count{MixSongID: c.MixSongID, Count: c.Count, CountText: c.CountText})
	}
	return out, nil
}
