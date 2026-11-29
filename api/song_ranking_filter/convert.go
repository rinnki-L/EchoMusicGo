package song_ranking_filter

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Ranking。对齐 song_ranking_filter.rs:59-62。
func Convert(raw []byte) (*Ranking, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	code := int64(0)
	if w.Errcode != nil {
		code = *w.Errcode
	}
	if failure := apierr.Success(w.Status, code); failure != nil {
		return nil, failure
	}
	var wr wireRanking
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &wr); err != nil {
			return nil, apierr.Decode()
		}
	}
	r := &Ranking{List: make([]Achievement, 0, len(wr.List))}
	for _, a := range wr.List {
		r.List = append(r.List, Achievement{Area: a.Area, Count: a.Count, Platform: a.Platform,
			TopRanking: a.TopRanking, LogoPic: a.LogoPic, Name: a.Name,
			PlatformName: a.PlatformName, SharePic: a.SharePic})
	}
	return r, nil
}
