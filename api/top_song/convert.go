package top_song

import (
	"strconv"

	"probe/api/catalog"
	"probe/api/songfacts"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → NewSongs。对齐 top_song.rs:220-432。
func Convert(raw []byte) (*NewSongs, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var rows []wireSong
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &rows); err != nil {
			return nil, apierr.Decode()
		}
	}
	songs := make([]NewSong, 0, len(rows))
	for _, s := range rows {
		rights, oggResources, _ := catalog.ApplyTrans(s.TransParam)

		resources := oggResources
		resources = append(resources, catalog.QualitySlots([]catalog.Slot{
			{
				Quality: "128", Hash: strPtr(s.Hash128), SizeBytes: s.Filesize128,
				DurationMS: s.Timelength128, BitRateBPS: s.Bitrate, Extension: strPtr(s.Extname),
				Privilege: s.Privilege128, PaymentType: s.PayType128,
				FailureCode: s.FailProcess128, DownloadStatus: s.Status128,
			},
			{
				Quality: "320", Hash: strPtr(s.Hash320), SizeBytes: s.Filesize320,
				DurationMS: s.Timelength320, Privilege: s.Privilege320, PaymentType: s.PayType320,
				FailureCode: s.FailProcess320, DownloadStatus: s.Status320,
			},
			{
				Quality: "flac", Hash: strPtr(s.HashFlac), SizeBytes: s.FilesizeFlac,
				DurationMS: s.TimelengthFlac, BitRateBPS: s.BitrateFlac, Privilege: s.PrivilegeFlac,
				PaymentType: s.PayTypeFlac, FailureCode: s.FailProcessFlac, DownloadStatus: s.StatusFlac,
			},
			{
				Quality: "high", Hash: strPtr(s.HashHigh), SizeBytes: s.FilesizeHigh,
				DurationMS: s.TimelengthHigh, BitRateBPS: s.BitrateHigh, Privilege: s.PrivilegeHigh,
				PaymentType: s.PayTypeHigh, FailureCode: s.FailProcessHigh, DownloadStatus: s.StatusHigh,
			},
			{
				Quality: "super", Hash: strPtr(s.HashSuper), SizeBytes: s.FilesizeSuper,
				DurationMS: s.TimelengthSuper, BitRateBPS: s.BitrateSuper,
				Extension: strPtr(s.ExtnameSuper), Privilege: s.PrivilegeSuper,
				PaymentType: s.PayTypeSuper, FailureCode: s.FailProcessSuper, DownloadStatus: s.StatusSuper,
			},
		})...)

		artistDetails := make([]domain.ArtistDetail, 0, len(s.Authors))
		artists := make([]domain.ArtistRef, 0, len(s.Authors))
		for _, a := range s.Authors {
			artistDetails = append(artistDetails, domain.ArtistDetail{
				ID:              a.AuthorID,
				Name:            a.AuthorName,
				AvatarURL:       strPtr(domain.CoverURL(a.SizableAvatar)),
				PublicationCode: a.IsPublish,
			})
			artists = append(artists, domain.ArtistRef{ID: a.AuthorID, Name: a.AuthorName})
		}

		videos := make([]domain.VideoReference, 0, 1)
		if s.VideoHash != "" {
			var id *string
			if s.VideoID != nil {
				id = strPtr(strconv.FormatUint(*s.VideoID, 10))
			}
			var track *string
			if s.VideoTrack != nil {
				track = strPtr(strconv.FormatUint(uint64(*s.VideoTrack), 10))
			}
			videos = append(videos, domain.VideoReference{
				ID: id, Hash: strPtr(s.VideoHash), Track: track,
				DurationMS: s.VideoTimelength, SizeBytes: s.VideoFilesize,
			})
		}

		aliases := make([]*uint32, 0, len(s.Remarks))
		related := make([]domain.RelatedVersion, 0, len(s.Remarks))
		for _, r := range s.Remarks {
			aliases = append(aliases, r.IsDefaultAlias)
			albumAudioID := ""
			if r.RelAlbumAudioID != nil {
				albumAudioID = strconv.FormatUint(*r.RelAlbumAudioID, 10)
			}
			related = append(related, domain.RelatedVersion{
				AlbumAudioID: albumAudioID, Remark: r.Remark, Kind: r.RemarkType,
			})
		}

		albumTitle := s.AlbumName
		publishDate := s.PublishDate
		songs = append(songs, NewSong{
			SongSummary: domain.SongSummary{
				ID:         s.AlbumAudioID,
				Hash:       s.Hash,
				Title:      s.Songname,
				Artists:    artists,
				AlbumID:    s.AlbumID,
				AlbumTitle: &albumTitle,
				DurationMS: s.Timelength,
				CoverURL:   domain.CoverURL(s.AlbumSizableCover),
				Privilege:  s.Privilege,
			},
			Metadata: Metadata{
				SongMetadata: domain.SongMetadata{
					AudioID:           s.AudioID,
					TitleSuffix:       titleSuffix(s.TransParam),
					AlbumAudioRemark:  s.AlbumAudioRemark,
					SourceFileName:    s.Filename,
					PublishedAt:       &publishDate,
					OriginalityCode:   rights.OriginalityCode,
					HasAccompaniment:  songfacts.Boolean(s.HasObbligato),
					AccompanimentCode: s.HasObbligato,
					PaymentType:       s.PayType,
					FailureCode:       s.FailProcess,
					OldCopyrightCode:  s.OldCpy,
					Rights:            *rights,
					Resources:         resources,
					Videos:            videos,
					Tags:              []domain.SongTag{},
					IPTags:            []domain.SongTag{},
					Recommendation:    domain.RecommendationText{Headline: s.RecommendReason},
					Artists:           artistDetails,
					RelatedVersions:   related,
				},
				Chart: Chart{
					RankID: s.RankID, Issue: s.Issue, RankCID: s.RankCID,
					Position: s.Sort, PreviousPosition: s.LastSort, Change: s.Offset,
				},
				DefaultAliasCodes: aliases,
			},
		})
	}
	return &NewSongs{Total: w.Total, Songs: songs}, nil
}

// titleSuffix 对齐 catalog_rights.rs:107-109：songname_suffix 原样返回，
// 空串仍是 Some("")（catalog.TitleSuffix 会过滤空串，语义不同）。
func titleSuffix(transParam any) *string {
	obj, ok := transParam.(map[string]any)
	if !ok {
		return nil
	}
	return jsonutil.OptionalText(obj["songname_suffix"])
}

func strPtr(s string) *string { return &s }
