package playlist_track_all_new

import (
	"probe/api/playlistsong"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

const codeAuthError int64 = 20017

// Convert 是纯函数：对齐 playlist_track_all_new.rs:96-205。
// info=null → 空数组；privilege 取 media_privilege。
func Convert(raw []byte) (*CloudPlaylistTracks, *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status != 1 && env.ErrorCode == codeAuthError {
		return nil, apierr.Authentication(codeAuthError)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	var data wireData
	if err := jsonutil.FromValue(env.Data, &data); err != nil {
		return nil, apierr.Decode()
	}
	var rows []wireSong
	if data.Info != nil {
		if err := jsonutil.FromValue(data.Info, &rows); err != nil {
			return nil, apierr.Decode()
		}
	}
	if rows == nil {
		rows = []wireSong{}
	}

	items := make([]CloudPlaylistTrack, 0, len(rows))
	for _, s := range rows {
		singers := singers(s.SingerInfo)
		metadata, apiErr := s.facts().Convert(s.Hash, s.Name, s.TimeLen, singers,
			nil, nil, s.MediaPayType, s.MediaFailProc, s.IsPublish, nil)
		if apiErr != nil {
			return nil, apiErr
		}
		metadata.AlbumDetailsID = s.AlbumInfo.ID

		var albumTitle *string
		if s.AlbumInfo.Name != "" {
			albumTitle = &s.AlbumInfo.Name
		}
		items = append(items, CloudPlaylistTrack{
			Song: domain.SongSummary{
				ID:               s.MixSongID,
				Hash:             s.Hash,
				Title:            playlistsong.DisplayTitle(s.Name, singers),
				Artists:          playlistsong.DisplayArtists(s.Name, singers),
				AlbumID:          s.AlbumID,
				AlbumTitle:       albumTitle,
				DurationMS:       s.TimeLen,
				CoverURL:         domain.CoverURL(s.Cover),
				Privilege:        s.MediaPrivilege,
				HasAccompaniment: metadata.HasAccompaniment,
			},
			Metadata:           metadata,
			FileID:             s.FileID,
			SortIndex:          s.Sort,
			FileSortIndex:      s.FSort,
			CollectedAtSeconds: s.CollectTime,
		})
	}

	return &CloudPlaylistTracks{
		Page: domain.Page[CloudPlaylistTrack]{
			Page:     data.Page,
			PageSize: toU32(data.PageSize),
			Total:    data.Count,
			Items:    items,
		},
		UserID:      data.UserID,
		CloudListID: data.ListID,
		Revision:    data.ListVer,
	}, nil
}

func toU32(v *uint64) *uint32 {
	if v == nil {
		return nil
	}
	if *v > 1<<32-1 {
		return nil
	}
	n := uint32(*v)
	return &n
}
