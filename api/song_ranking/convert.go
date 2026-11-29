package song_ranking

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Ranking。对齐 song_ranking.rs:65-68。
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
	r := &Ranking{AlbumAudioID: wr.AlbumAudioID, PlatformNum: wr.PlatformNum,
		PlatformTotal: wr.PlatformTotal, Title1: wr.Title1, Title2: wr.Title2,
		Info: make([]Achievement, 0, len(wr.Info))}
	for _, a := range wr.Info {
		r.Info = append(r.Info, Achievement{Platform: a.Platform, RankingNum: a.RankingNum,
			RankingTimes: a.RankingTimes, PlatformName: a.PlatformName,
			PlatformLogo: a.PlatformLogo, LastTime: a.LastTime})
	}
	return r, nil
}
