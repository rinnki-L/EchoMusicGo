package playlist_track_all_new

import "probe/api/playlistsong"

// wireFacts 对齐 util/playlist_song.rs:85-112 的 Facts（#[serde(flatten)]）。
// 上游 30+ key ALLOWLIST 见模块 convert 的 decode_value 调用：它约束的是
// 解码失败诊断中允许出现的字段名，而非改变解码行为。Go 版用私有结构 +
// jsonutil 宽容解码达到同等安全性质（未知键忽略，错误只含字段名不含值）；
// 这是相对于逐 key ALLOWLIST 的简化，已在报告说明。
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
