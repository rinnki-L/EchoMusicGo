package playlist_track_all

import (
	"probe/api/playlistsong"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 playlist_track_all.rs:78-128。
// timelen 即毫秒（无偏移）；title 去 " artist - " 前缀与扩展名；
// artists 用 display_artists；album_title 总是 Some（可为空串）。
func Convert(raw []byte, page, pageSize uint32) (*domain.Page[PublicPlaylistTrack], *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	var data wireData
	if err := jsonutil.FromValue(env.Data, &data); err != nil {
		return nil, apierr.Decode()
	}

	items := make([]PublicPlaylistTrack, 0, len(data.Songs))
	for _, s := range data.Songs {
		singers := singers(s.SingerInfo)
		metadata, apiErr := s.facts().Convert(s.Hash, s.Name, s.TimeLen, singers,
			related(s.RelateGoods), downloads(s.Download), nil, nil, nil, s.HasObbligato)
		if apiErr != nil {
			return nil, apiErr
		}
		metadata.AlbumDetailsID = s.AlbumInfo.ID
		albumTitle := s.AlbumInfo.Name
		items = append(items, PublicPlaylistTrack{
			Song: domain.SongSummary{
				ID:               s.MixSongID,
				Hash:             s.Hash,
				Title:            playlistsong.DisplayTitle(s.Name, singers),
				Artists:          playlistsong.DisplayArtists(s.Name, singers),
				AlbumID:          s.AlbumID,
				AlbumTitle:       &albumTitle,
				DurationMS:       s.TimeLen,
				CoverURL:         domain.CoverURL(s.Cover),
				Privilege:        s.Privilege,
				HasAccompaniment: metadata.HasAccompaniment,
			},
			Metadata:           metadata,
			FileID:             s.FileID,
			SortIndex:          s.Sort,
			CollectedAtSeconds: s.CollectTime,
		})
	}

	pg, ps := page, pageSize
	return &domain.Page[PublicPlaylistTrack]{
		Page:     &pg,
		PageSize: &ps,
		Total:    data.Count,
		Items:    items,
	}, nil
}
