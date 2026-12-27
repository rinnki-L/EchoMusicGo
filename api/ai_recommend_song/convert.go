package ai_recommend_song

import (
	"probe/api/aifree"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → FreeListenSongs。对齐 ai_recommend_song.rs:553-566。
// 注意：免费听列表本身用 Song::convert（不回退歌名），与 convert_song 不同。
func Convert(raw []byte) (*FreeListenSongs, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.Errcode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	out := &FreeListenSongs{Songs: make([]domain.DiscoverySong, 0, len(d.List)), CardInfo: d.CardInfo}
	for _, rawSong := range d.List {
		root, err := aifree.Parse(rawSong)
		if err != nil {
			return nil, apierr.Decode()
		}
		song, err := convertSongCore(root, false)
		if err != nil {
			return nil, err
		}
		out.Songs = append(out.Songs, *song)
	}
	return out, nil
}
