package album_songs

import (
	"encoding/json"

	"probe/api/catalog"
	"probe/api/songfacts"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → AlbumTracks。对齐 album_songs.rs:187-334：
// audio_info.duration 已是毫秒；trans_param 失败 → rights=None，不整体失败。
func Convert(raw []byte, page, pageSize uint32) (*AlbumTracks, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	return FromSongs(w.Data, w.Extra.DiscCount, page, pageSize)
}

// FromSongs 是 album_songs.rs:227-334 from_songs 的导出实现，供 album_audios 的
// 联合响应复用（data 为含 total/songs|song_list 的对象；discCount 已由调用方
// 从 audio extra.disc_cnt 摘出）。
func FromSongs(data json.RawMessage, discCount *uint32, page, pageSize uint32) (*AlbumTracks, error) {
	var d wireData
	if err := jsonutil.Decode(data, &d); err != nil {
		return nil, apierr.Decode()
	}
	songs := d.Songs
	if len(songs) == 0 {
		songs = d.SongList
	}
	items := make([]AlbumTrack, 0, len(songs))
	for _, item := range songs {
		rights, oggResources, _ := catalog.ApplyTrans(item.TransParam)
		payType := item.Deprecated.PayType
		privileges := item.Copyright

		resources := oggResources
		resources = append(resources, catalog.QualitySlots([]catalog.Slot{
			{
				Quality: "128", Hash: strPtr(item.AudioInfo.Hash128),
				SizeBytes: item.AudioInfo.Filesize128, DurationMS: item.AudioInfo.Duration128,
				BitRateBPS: item.AudioInfo.Bitrate, Extension: strPtr(item.AudioInfo.Extname),
				Privilege: privileges.Privilege128, PaymentType: payType,
			},
			{
				Quality: "320", Hash: strPtr(item.AudioInfo.Hash320),
				SizeBytes: item.AudioInfo.Filesize320, DurationMS: item.AudioInfo.Duration320,
				Privilege: privileges.Privilege320, PaymentType: payType,
			},
			{
				Quality: "flac", Hash: strPtr(item.AudioInfo.HashFlac),
				SizeBytes: item.AudioInfo.FilesizeFlac, DurationMS: item.AudioInfo.DurationFlac,
				BitRateBPS: item.AudioInfo.BitrateFlac, Privilege: privileges.PrivilegeFlac,
				PaymentType: payType,
			},
			{
				Quality: "high", Hash: strPtr(item.AudioInfo.HashHigh),
				SizeBytes: item.AudioInfo.FilesizeHigh, DurationMS: item.AudioInfo.DurationHigh,
				BitRateBPS: item.AudioInfo.BitrateHigh, PaymentType: payType,
			},
			{
				Quality: "super", Hash: strPtr(item.AudioInfo.HashSuper),
				SizeBytes: item.AudioInfo.FilesizeSuper, DurationMS: item.AudioInfo.DurationSuper,
				BitRateBPS: item.AudioInfo.BitrateSuper, Extension: strPtr(item.AudioInfo.ExtnameSuper),
				PaymentType: payType,
			},
		})...)

		artists := make([]domain.ArtistRef, 0, len(item.Authors))
		for _, author := range item.Authors {
			artists = append(artists, domain.ArtistRef{ID: author.AuthorID, Name: author.AuthorName})
		}
		albumTitle := item.AlbumInfo.AlbumName
		hasAccompaniment := songfacts.Boolean(item.Extend.HasObbligato)

		items = append(items, AlbumTrack{
			Song: domain.SongSummary{
				ID:               item.Base.AlbumAudioID,
				Hash:             item.AudioInfo.Hash,
				Title:            item.Base.AudioName,
				Artists:          artists,
				AlbumID:          item.Base.AlbumID,
				AlbumTitle:       &albumTitle,
				DurationMS:       item.AudioInfo.Duration,
				CoverURL:         domain.CoverURL(item.AlbumInfo.Cover),
				Privilege:        privileges.Privilege,
				HasAccompaniment: hasAccompaniment,
			},
			Metadata: domain.CatalogSongFacts{
				PaymentType:      payType,
				OldCopyrightCode: item.Deprecated.OldCpy,
				OriginalityCode:  rights.OriginalityCode,
				Rights:           rights,
				Resources:        resources,
			},
			Disc:              item.Extend.Disc,
			Position:          item.Extend.Sort,
			HasAccompaniment:  hasAccompaniment,
			AccompanimentCode: item.Extend.HasObbligato,
		})
	}

	return &AlbumTracks{
		Page: domain.Page[AlbumTrack]{
			Page:     &page,
			PageSize: &pageSize,
			Total:    d.Total,
			Items:    items,
		},
		DiscCount: discCount,
	}, nil
}

func strPtr(s string) *string { return &s }
