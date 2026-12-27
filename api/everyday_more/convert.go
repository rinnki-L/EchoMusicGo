package everyday_more

import (
	"probe/api/recommend"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → More。对齐 everyday_more.rs:31-40。
func Convert(raw []byte) (*More, error) {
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
	out := &More{Songs: make([]domain.DiscoverySong, 0, len(d.SongList)), ReportedCount: d.SongListSize}
	for _, rawSong := range d.SongList {
		song, err := recommend.Song(rawSong)
		if err != nil {
			return nil, err
		}
		out.Songs = append(out.Songs, *song)
	}
	return out, nil
}
