// Package kmr_audio_mv 对应上游 module/kmr_audio_mv.rs（歌曲关联 MV）。
package kmr_audio_mv

import "encoding/json"

// wire 对齐 kmr_audio_mv.rs:13-21。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireRow 对齐 kmr_audio_mv.rs:22-76。
type wireRow struct {
	IsPublish       *uint32         `json:"is_publish"`
	IsUGC           *uint32         `json:"is_ugc"`
	IsShort         *uint32         `json:"is_short"`
	IsOther         *uint32         `json:"is_other"`
	RowStatus       *uint32         `json:"__status"`
	VideoID         *uint64         `json:"video_id"`
	AlbumAudioID    *uint64         `json:"album_audio_id"`
	MvName          string          `json:"mv_name"`
	Singer          string          `json:"singer"`
	HDPic           string          `json:"hdpic"`
	Desc            string          `json:"desc"`
	PublishTime     string          `json:"publish_time"`
	Duration        *uint64         `json:"duration"`
	PlayTimes       *uint64         `json:"play_times"`
	CollectionTotal *uint64         `json:"collection_total"`
	DownloadTotal   *uint64         `json:"download_total"`
	IsRecommend     *uint32         `json:"is_recommend"`
	Remark          string          `json:"remark"`
	Authors         []wireAuthor    `json:"authors"`
	Tags            []wireTag       `json:"tags"`
	H264            wireResolutions `json:"h264"`
	H265            wireResolutions `json:"h265"`
	Mkv             wireResolutions `json:"mkv"`
}

// wireAuthor 对齐 util/video.rs:3-13。
type wireAuthor struct {
	AuthorID      *uint64 `json:"author_id"`
	AuthorName    string  `json:"author_name"`
	SizableAvatar string  `json:"sizable_avatar"`
}

// wireTag 对齐 util/video.rs:67-75。
type wireTag struct {
	TagID   *uint64 `json:"tag_id"`
	TagName string  `json:"tag_name"`
}

// wireResolutions 对齐 util/video.rs:76-130。
type wireResolutions struct {
	LDHash      string  `json:"ld_hash"`
	LDWidth     *uint64 `json:"ld_width"`
	LDHeight    *uint64 `json:"ld_height"`
	LDFilesize  *uint64 `json:"ld_filesize"`
	LDBitrate   *uint64 `json:"ld_bitrate"`
	SDHash      string  `json:"sd_hash"`
	SDWidth     *uint64 `json:"sd_width"`
	SDHeight    *uint64 `json:"sd_height"`
	SDFilesize  *uint64 `json:"sd_filesize"`
	SDBitrate   *uint64 `json:"sd_bitrate"`
	HDHash      string  `json:"hd_hash"`
	HDWidth     *uint64 `json:"hd_width"`
	HDHeight    *uint64 `json:"hd_height"`
	HDFilesize  *uint64 `json:"hd_filesize"`
	HDBitrate   *uint64 `json:"hd_bitrate"`
	FHDHash     string  `json:"fhd_hash"`
	FHDWidth    *uint64 `json:"fhd_width"`
	FHDHeight   *uint64 `json:"fhd_height"`
	FHDFilesize *uint64 `json:"fhd_filesize"`
	FHDBitrate  *uint64 `json:"fhd_bitrate"`
	QHDHash     string  `json:"qhd_hash"`
	QHDWidth    *uint64 `json:"qhd_width"`
	QHDHeight   *uint64 `json:"qhd_height"`
	QHDFilesize *uint64 `json:"qhd_filesize"`
	QHDBitrate  *uint64 `json:"qhd_bitrate"`
}
