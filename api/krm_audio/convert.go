package krm_audio

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：单个响应 → []SongPresentation。对齐 krm_audio.rs:133-213：
// __status=1 且无 base 的记录跳过；album_info=null 时回退 base.album_name 且封面为空。
func Convert(raw []byte) ([]SongPresentation, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var values []json.RawMessage
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &values); err != nil {
			return nil, apierr.Decode()
		}
	}
	result := make([]SongPresentation, 0, len(values))
	for _, value := range values {
		parsed, err := jsonutil.Parse(value)
		if err != nil {
			return nil, apierr.Decode()
		}
		obj, _ := parsed.(map[string]any)
		status, _ := jsonutil.Unsigned(obj["__status"])
		if status == 1 {
			if _, hasBase := obj["base"]; !hasBase {
				continue
			}
		}
		var record wireRecord
		if err := jsonutil.Decode(value, &record); err != nil {
			return nil, apierr.Decode()
		}
		var albumPublishedAt *string
		if record.AlbumInfo != nil {
			albumPublishedAt = record.AlbumInfo.PublishDate
		}
		extra := wireExtra{}
		if record.Extra != nil {
			extra = *record.Extra
		}
		information := SongInformation{
			PublishedAt:      record.Base.PublishDate,
			AlbumPublishedAt: albumPublishedAt,
			Language:         record.Base.Language,
			Lyricist:         extra.Lyrics,
			Composer:         extra.Composer,
			BPM:              extra.BPM,
			TempoCode:        extra.BPMType,
			TempoDescription: extra.BPMDesc,
		}
		albumTitle := record.Base.AlbumName
		cover := ""
		if record.AlbumInfo != nil {
			albumTitle = record.AlbumInfo.AlbumName
			cover = domain.CoverURL(record.AlbumInfo.Cover)
		}
		artists := make([]domain.ArtistDetail, 0, len(record.Authors))
		for _, a := range record.Authors {
			artists = append(artists, domain.ArtistDetail{
				ID:              a.Base.AuthorID,
				Name:            a.Base.AuthorName,
				AvatarURL:       strPtr(domain.CoverURL(a.Base.Avatar)),
				PublicationCode: a.Base.IsPublish,
			})
		}
		result = append(result, SongPresentation{
			ID:          record.Base.AlbumAudioID,
			Title:       record.Base.Songname,
			AlbumID:     record.Base.AlbumID,
			AlbumTitle:  albumTitle,
			CoverURL:    cover,
			Artists:     artists,
			Information: information,
		})
	}
	return result, nil
}

func strPtr(s string) *string { return &s }
