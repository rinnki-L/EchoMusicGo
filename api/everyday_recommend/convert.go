package everyday_recommend

import (
	"probe/api/recommend"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → DailyRecommendations。对齐 everyday_recommend.rs:26-37。
func Convert(raw []byte) (*DailyRecommendations, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	out := &DailyRecommendations{
		Songs: make([]domain.DiscoverySong, 0, len(d.SongList)), Date: d.CreationDate, Subtitle: d.SubTitle,
	}
	for _, rawSong := range d.SongList {
		song, err := recommend.Song(rawSong)
		if err != nil {
			return nil, err
		}
		out.Songs = append(out.Songs, *song)
	}
	return out, nil
}
