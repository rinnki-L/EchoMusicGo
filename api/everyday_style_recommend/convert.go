package everyday_style_recommend

import (
	"probe/api/recommend"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → StyleRecommendations。对齐 everyday_style_recommend.rs:49-59。
func Convert(raw []byte) (*StyleRecommendations, error) {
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
	out := &StyleRecommendations{Songs: make([]domain.DiscoverySong, 0, len(d.SongList)), Groups: make([]Group, 0, len(d.TagInfo))}
	for _, rawSong := range d.SongList {
		song, err := recommend.Song(rawSong)
		if err != nil {
			return nil, err
		}
		out.Songs = append(out.Songs, *song)
	}
	for _, g := range d.TagInfo {
		tags := make([]Tag, 0, len(g.Child))
		for _, t := range g.Child {
			tags = append(tags, Tag{ID: t.ID, Name: t.Name, Selected: t.Selected})
		}
		out.Groups = append(out.Groups, Group{Name: g.Name, Child: tags})
	}
	return out, nil
}
