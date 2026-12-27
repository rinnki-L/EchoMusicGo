// Package user_video_collect 对应上游 crates/echo-api/src/module/user_video_collect.rs：
// 已收藏的混合视频分页（/collectservice/v2/collect_list_mixvideo）。
// 保留每档清晰度 hash/字节数、第一条关联歌曲与 provider 扩展。
package user_video_collect

import "encoding/json"

// wireData 对齐 user_video_collect.rs:19-25。
type wireData struct {
	Ctotal *uint64 `json:"ctotal"`
	Ver    *uint64 `json:"ver"`
	Info   any     `json:"info"`
}

// wireRow 对齐 user_video_collect.rs:27-70。
type wireRow struct {
	VideoID       *uint64 `json:"video_id"`
	VideoIDBefore *uint64 `json:"video_id_before"`
	VideoName     string  `json:"video_name"`
	Remark        string  `json:"remark"`
	Intro         string  `json:"intro"`
	Provider      string  `json:"provider"`
	Timelength    *uint64 `json:"timelength"`
	Picsize       *uint64 `json:"picsize"`
	Hdpic         string  `json:"hdpic"`

	LDHash     string `json:"ld_hash"`
	SDHash     string `json:"sd_hash"`
	HDHash     string `json:"hd_hash"`
	FHDHash    string `json:"fhd_hash"`
	QHDHash    string `json:"qhd_hash"`
	MkvSDHash  string `json:"mkv_sd_hash"`
	MkvQHDHash string `json:"mkv_qhd_hash"`
	MvHash     string `json:"mv_hash"`

	LDFilesize     *uint64 `json:"ld_filesize"`
	SDFilesize     *uint64 `json:"sd_filesize"`
	HDFilesize     *uint64 `json:"hd_filesize"`
	FHDFilesize    *uint64 `json:"fhd_filesize"`
	QHDFilesize    *uint64 `json:"qhd_filesize"`
	MkvSDFilesize  *uint64 `json:"mkv_sd_filesize"`
	MkvQHDFilesize *uint64 `json:"mkv_qhd_filesize"`

	IsPublish   *uint32 `json:"is_publish"`
	IsShort     *uint32 `json:"is_short"`
	UserID      *uint64 `json:"user_id"`
	UserPic     string  `json:"user_pic"`
	CollectTime *uint64 `json:"collect_time"`

	RelateSong any `json:"relate_song"`

	Extension map[string]json.RawMessage `json:"-"`
}

// wireRelateSong 对齐 user_video_collect.rs:72-81。
type wireRelateSong struct {
	ID          string                     `json:"id"`
	RelateSongs any                        `json:"relate_songs"`
	Extension   map[string]json.RawMessage `json:"-"`
}

// wireRelatedSong 对齐 user_video_collect.rs:83-105。
type wireRelatedSong struct {
	AlbumAudioID   *uint64                    `json:"album_audio_id"`
	AudioInfoHash  string                     `json:"audio_info_hash"`
	AuthorName     string                     `json:"author_name"`
	SongName       string                     `json:"song_name"`
	SongCover      string                     `json:"song_cover"`
	IsOriginalSong *uint32                    `json:"is_original_song"`
	IsVip          *uint32                    `json:"is_vip"`
	Privilege      *uint32                    `json:"privilege"`
	LikeRate       *uint64                    `json:"like_rate"`
	StartPosition  *uint64                    `json:"start_position"`
	LabelList      any                        `json:"label_list"`
	Extension      map[string]json.RawMessage `json:"-"`
}
