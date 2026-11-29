package playlist_track_all

import "probe/api/playlistsong"

// wireFacts 对齐 util/playlist_song.rs:85-112 的 Facts（#[serde(flatten)]）。
// 扁平字段照抄；jsonutil 宽容解码忽略未知键，错误信息只含字段名不含值。
type wireFacts struct {
	AudioID     *uint64             `json:"audio_id"`
	Language    *string             `json:"language"`
	PublishDate *string             `json:"publish_date"`
	MediaOldCpy *uint32             `json:"media_old_cpy"`
	MVHash      *string             `json:"mvhash"`
	MVType      *uint32             `json:"mvtype"`
	MVTrack     *uint32             `json:"mvtrack"`
	Size        *uint64             `json:"size"`
	Bitrate     *uint64             `json:"bitrate"`
	ExtName     *string             `json:"extname"`
	TransParam  any                 `json:"trans_param"`
	TagMap      *map[string]*uint64 `json:"tagmap"`
	Remark      *string             `json:"remark"`
}

func (f wireFacts) facts() playlistsong.Facts {
	return playlistsong.Facts{
		AudioID:     f.AudioID,
		Language:    f.Language,
		PublishDate: f.PublishDate,
		MediaOldCpy: f.MediaOldCpy,
		MVHash:      f.MVHash,
		MVType:      f.MVType,
		MVTrack:     f.MVTrack,
		Size:        f.Size,
		Bitrate:     f.Bitrate,
		ExtName:     f.ExtName,
		TransParam:  f.TransParam,
		TagMap:      f.TagMap,
		Remark:      f.Remark,
	}
}

func singers(rows []wireSinger) []playlistsong.Singer {
	out := make([]playlistsong.Singer, 0, len(rows))
	for _, s := range rows {
		out = append(out, playlistsong.FromParts(s.ID, s.Name, s.Avatar, s.Publish))
	}
	return out
}

func related(rows *[]wireRelated) []playlistsong.RelatedResource {
	if rows == nil {
		return nil
	}
	out := make([]playlistsong.RelatedResource, 0, len(*rows))
	for _, r := range *rows {
		out = append(out, playlistsong.RelatedResource{
			Hash:      r.Hash,
			Size:      r.Size,
			Bitrate:   r.Bitrate,
			Privilege: r.Privilege,
			Level:     r.Level,
		})
	}
	return out
}

func downloads(rows *[]wireDownload) []playlistsong.Download {
	if rows == nil {
		return nil
	}
	out := make([]playlistsong.Download, 0, len(*rows))
	for _, d := range *rows {
		out = append(out, playlistsong.Download{
			Hash:        d.Hash,
			Status:      d.Status,
			PayType:     d.PayType,
			FailProcess: d.FailProcess,
		})
	}
	return out
}
