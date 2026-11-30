package artist_songs

import (
	"probe/api/catalog"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Page<ArtistSong>。对齐 artist_audios_new.rs:198-342。
func Convert(raw []byte, page, pageSize uint32) (*domain.Page[ArtistSong], error) {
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
	items := make([]ArtistSong, 0, len(d.Songs))
	for _, song := range d.Songs {
		rights, oggResources, _ := catalog.ApplyTrans(song.Copyright.TransParam)
		privileges := song.PrivilegeDownload
		cover := domain.CoverURL(song.AlbumInfo.Cover)
		if rights.CoverURL != nil {
			cover = *rights.CoverURL
		}
		payType := song.GoodsInfo.AudioPayType

		resources := oggResources
		resources = append(resources, catalog.QualitySlots([]catalog.Slot{
			{
				Quality: "128", Hash: strPtr(song.AudioInfo.Hash),
				SizeBytes: song.AudioInfo.Filesize, DurationMS: song.AudioInfo.Timelength,
				BitRateBPS: song.AudioInfo.Bitrate, Extension: strPtr(song.AudioInfo.Extname),
				Privilege: privileges.Privilege128, PaymentType: payType,
				FailureCode: privileges.FailProcess128,
			},
			{
				Quality: "320", Hash: strPtr(song.AudioInfo.Hash320),
				SizeBytes: song.AudioInfo.Filesize320, DurationMS: song.AudioInfo.Timelength320,
				Privilege: privileges.Privilege320, PaymentType: payType,
				FailureCode: privileges.FailProcess128,
			},
			{
				Quality: "flac", Hash: strPtr(song.AudioInfo.HashFlac),
				SizeBytes: song.AudioInfo.FilesizeFlac, DurationMS: song.AudioInfo.TimelengthFlac,
				BitRateBPS: song.AudioInfo.BitrateFlac, Privilege: privileges.PrivilegeFlac,
				PaymentType: payType, FailureCode: privileges.FailProcess128,
			},
			{
				Quality: "high", Hash: strPtr(song.AudioInfo.HashHigh),
				SizeBytes: song.AudioInfo.FilesizeHigh, DurationMS: song.AudioInfo.TimelengthHigh,
				BitRateBPS: song.AudioInfo.BitrateHigh, Privilege: privileges.PrivilegeHigh,
				PaymentType: payType, FailureCode: privileges.FailProcess128,
			},
			{
				Quality: "super", Hash: strPtr(song.AudioInfo.HashSuper),
				SizeBytes: song.AudioInfo.FilesizeSuper, DurationMS: song.AudioInfo.TimelengthSuper,
				BitRateBPS: song.AudioInfo.BitrateSuper, Extension: strPtr(song.AudioInfo.ExtnameSuper),
				Privilege: privileges.PrivilegeSuper, PaymentType: payType,
				FailureCode: privileges.FailProcess128,
			},
		})...)

		artists := make([]domain.ArtistRef, 0, len(song.Authors))
		for _, author := range song.Authors {
			name := author.AuthorName
			if author.Base.AuthorName != "" {
				name = author.Base.AuthorName
			}
			if name == "" {
				continue
			}
			id := author.AuthorID
			if author.Base.AuthorID != nil {
				id = author.Base.AuthorID
			}
			artists = append(artists, domain.ArtistRef{ID: id, Name: name})
		}
		id := song.AlbumAudioID
		if id == "" {
			id = song.AudioInfo.Hash
		}
		albumTitle := song.AlbumInfo.AlbumName
		privilege := privileges.Privilege
		if privilege == nil {
			privilege = privileges.Privilege128
		}
		originality := song.Extra.IsOriginal
		if originality == nil {
			originality = rights.OriginalityCode
		}

		items = append(items, ArtistSong{
			SongSummary: domain.SongSummary{
				ID:         id,
				Hash:       song.AudioInfo.Hash,
				Title:      song.AudioName,
				Artists:    artists,
				AlbumID:    song.AlbumID,
				AlbumTitle: &albumTitle,
				DurationMS: song.AudioInfo.Timelength,
				CoverURL:   cover,
				Privilege:  privilege,
			},
			Metadata: domain.CatalogSongFacts{
				PaymentType:      payType,
				FailureCode:      privileges.FailProcess128,
				OldCopyrightCode: song.Copyright.OldCpy,
				OriginalityCode:  originality,
				Rights:           rights,
				Resources:        resources,
			},
		})
	}
	return &domain.Page[ArtistSong]{
		Page:     &page,
		PageSize: &pageSize,
		Total:    d.Total,
		Items:    items,
	}, nil
}

func strPtr(s string) *string { return &s }
