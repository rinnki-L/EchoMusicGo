package rank_audio

import (
	"strconv"

	"probe/api/catalog"
	"probe/api/songfacts"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → RankSongs。对齐 rank_audio.rs:208-406。
func Convert(raw []byte) (*RankSongs, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var d wireData
	if err := jsonutil.Decode(w.Data, &d); err != nil {
		return nil, apierr.Decode()
	}
	songs := make([]domain.DiscoverySong, 0, len(d.SongList))
	for _, s := range d.SongList {
		rights, oggResources, _ := catalog.ApplyTrans(s.TransParam)

		artists := make([]domain.ArtistRef, 0, len(s.Authors))
		artistDetails := make([]domain.ArtistDetail, 0, len(s.Authors))
		for _, a := range s.Authors {
			artists = append(artists, domain.ArtistRef{ID: a.AuthorID, Name: a.AuthorName})
			artistDetails = append(artistDetails, domain.ArtistDetail{
				ID:              a.AuthorID,
				Name:            a.AuthorName,
				AvatarURL:       strPtr(domain.CoverURL(a.SizableAvatar)),
				PublicationCode: nil,
			})
		}

		resources := oggResources
		resources = append(resources, catalog.QualitySlots([]catalog.Slot{
			{
				Quality: "128", Hash: strPtr(s.AudioInfo.Hash128),
				SizeBytes: s.AudioInfo.Filesize128, DurationMS: s.AudioInfo.Duration128,
				BitRateBPS: s.AudioInfo.Bitrate, Extension: strPtr(s.AudioInfo.Extname),
				Privilege: s.PrivilegeDownload["privilege_128"], PaymentType: s.Deprecated.PayType128,
				FailureCode: s.PrivilegeDownload["fail_process_128"], DownloadStatus: s.UserDownload["status_128"],
			},
			{
				Quality: "320", Hash: strPtr(s.AudioInfo.Hash320),
				SizeBytes: s.AudioInfo.Filesize320, DurationMS: s.AudioInfo.Duration320,
				Privilege: s.PrivilegeDownload["privilege_320"], PaymentType: s.Deprecated.PayType320,
				FailureCode: s.PrivilegeDownload["fail_process_320"], DownloadStatus: s.UserDownload["status_320"],
			},
			{
				Quality: "flac", Hash: strPtr(s.AudioInfo.HashFlac),
				SizeBytes: s.AudioInfo.FilesizeFlac, DurationMS: s.AudioInfo.DurationFlac,
				BitRateBPS: s.AudioInfo.BitrateFlac, Privilege: s.PrivilegeDownload["privilege_flac"],
				PaymentType: s.Deprecated.PayTypeFlac,
				FailureCode: s.PrivilegeDownload["fail_process_flac"], DownloadStatus: s.UserDownload["status_flac"],
			},
			{
				Quality: "high", Hash: strPtr(s.AudioInfo.HashHigh),
				SizeBytes: s.AudioInfo.FilesizeHigh, DurationMS: s.AudioInfo.DurationHigh,
				BitRateBPS: s.AudioInfo.BitrateHigh, Privilege: s.PrivilegeDownload["privilege_high"],
				PaymentType: s.Deprecated.PayTypeHigh,
				FailureCode: s.PrivilegeDownload["fail_process_high"], DownloadStatus: s.UserDownload["status_high"],
			},
			{
				Quality: "super", Hash: strPtr(s.AudioInfo.HashSuper),
				SizeBytes: s.AudioInfo.FilesizeSuper, DurationMS: s.AudioInfo.DurationSuper,
				BitRateBPS: s.AudioInfo.BitrateSuper, Extension: strPtr(s.AudioInfo.ExtnameSuper),
				Privilege: s.PrivilegeDownload["privilege_super"], PaymentType: s.Deprecated.PayTypeSuper,
				FailureCode: s.PrivilegeDownload["fail_process_super"], DownloadStatus: s.UserDownload["status_super"],
			},
		})...)

		videos := make([]domain.VideoReference, 0, len(s.MvData)+1)
		for _, mv := range s.MvData {
			videos = append(videos, domain.VideoReference{
				ID: strPtr(mv.ID), Hash: strPtr(mv.Hash), Kind: mv.Typ, Track: strPtr(mv.Trk),
			})
		}
		if s.VideoInfo.VideoHash != "" ||
			(s.VideoInfo.VideoID != nil && *s.VideoInfo.VideoID != 0) ||
			(s.VideoInfo.VideoTimelength != nil && *s.VideoInfo.VideoTimelength != 0) ||
			(s.VideoInfo.VideoFilesize != nil && *s.VideoInfo.VideoFilesize != 0) {
			var id *string
			if s.VideoInfo.VideoID != nil {
				id = strPtr(strconv.FormatUint(*s.VideoInfo.VideoID, 10))
			}
			var track *string
			if s.VideoInfo.VideoTrack != nil {
				track = strPtr(strconv.FormatUint(uint64(*s.VideoInfo.VideoTrack), 10))
			}
			videos = append(videos, domain.VideoReference{
				ID: id, Hash: strPtr(s.VideoInfo.VideoHash), Track: track,
				DurationMS: s.VideoInfo.VideoTimelength, SizeBytes: s.VideoInfo.VideoFilesize,
			})
		}

		related := make([]domain.RelatedVersion, 0, len(s.Remarks))
		for _, r := range s.Remarks {
			id := ""
			if r.RelAlbumAudioID != nil {
				id = strconv.FormatUint(*r.RelAlbumAudioID, 10)
			}
			related = append(related, domain.RelatedVersion{
				AlbumAudioID: id, Remark: r.Remark, Kind: r.Kind,
			})
		}

		albumTitle := s.AlbumInfo.AlbumName
		songs = append(songs, domain.DiscoverySong{
			SongSummary: domain.SongSummary{
				ID:         s.AlbumAudioID,
				Hash:       s.AudioInfo.Hash128,
				Title:      s.Songname,
				Artists:    artists,
				AlbumID:    s.AlbumID,
				AlbumTitle: &albumTitle,
				DurationMS: s.AudioInfo.Duration128,
				CoverURL:   domain.CoverURL(s.AlbumInfo.SizableCover),
				Privilege:  s.PrivilegeDownload["privilege"],
			},
			Metadata: domain.SongMetadata{
				AudioID:           s.AudioID,
				AlbumAudioRemark:  s.Business.AlbumAudioRemark,
				SourceFileName:    s.Business.Filename,
				PublicationCode:   s.IsPublish,
				OriginalityCode:   rights.OriginalityCode,
				HasAccompaniment:  songfacts.Boolean(s.HasObbligato),
				AccompanimentCode: s.HasObbligato,
				PaymentType:       s.Deprecated.PayType,
				FailureCode:       s.PrivilegeDownload["fail_process"],
				OldCopyrightCode:  s.Deprecated.OldCpy,
				Rights:            *rights,
				Resources:         resources,
				Videos:            videos,
				Tags:              []domain.SongTag{},
				IPTags:            []domain.SongTag{},
				Recommendation:    domain.RecommendationText{Headline: s.Business.RecommendReason},
				Ranking: &domain.RankingPosition{
					RankID:                   s.Business.RankID,
					Issue:                    s.Business.Issue,
					RankCID:                  s.RankCID,
					Position:                 s.Business.Sort,
					PreviousPosition:         s.Business.LastSort,
					OriginalPosition:         s.Business.OriginalIndex,
					PreviousOriginalPosition: s.Business.LastOriginalIndex,
					Change:                   s.Business.Offset,
					PublishedAt:              s.Business.RankIDPublishDate,
				},
				Artists:         artistDetails,
				RelatedVersions: related,
			},
		})
	}
	return &RankSongs{Total: d.Total, Songs: songs}, nil
}

func strPtr(s string) *string { return &s }
