// Package video_detail 对应上游 crates/echo-api/src/module/video_detail.rs：
// MV 详情（/v1/video，kmr 网关）。响应把 H.264 压平进行、H.265/MKV 用带后缀
// 字段描述，再统一整理成源列表与编码列表（见 util/video.rs 的 Video）。
package video_detail

import (
	"encoding/json"

	"probe/api/videokit"
)

// wireRow 对齐 video_detail.rs:19-96。H.264 用匿名内嵌的 Resolutions 承接
// #[serde(flatten)]（无后缀 ld_hash 等）；H.265/MKV 用显式后缀字段。
type wireRow struct {
	VideoID         *uint64 `json:"video_id"`
	AlbumAudioID    *uint64 `json:"album_audio_id"`
	Hdpic           string  `json:"hdpic"`
	PlayTimes       *uint64 `json:"play_times"`
	CollectionTotal *uint64 `json:"collection_total"`
	DownloadTotal   *uint64 `json:"download_total"`
	IsRecommend     *uint32 `json:"is_recommend"`
	Remark          string  `json:"remark"`
	Authors         any     `json:"authors"`
	VideoName       string  `json:"video_name"`
	AuthorName      string  `json:"author_name"`
	Intro           string  `json:"intro"`
	PublishDate     string  `json:"publish_date"`
	Timelength      *uint64 `json:"timelength"`

	// H.265（_265 后缀）
	LDHash265      string  `json:"ld_hash_265"`
	LDFilesize265  *uint64 `json:"ld_filesize_265"`
	LDBitrate265   *uint64 `json:"ld_bitrate_265"`
	LDWidth265     *uint64 `json:"ld_width_265"`
	LDHeight265    *uint64 `json:"ld_height_265"`
	SDHash265      string  `json:"sd_hash_265"`
	SDFilesize265  *uint64 `json:"sd_filesize_265"`
	SDBitrate265   *uint64 `json:"sd_bitrate_265"`
	SDWidth265     *uint64 `json:"sd_width_265"`
	SDHeight265    *uint64 `json:"sd_height_265"`
	HDHash265      string  `json:"hd_hash_265"`
	HDFilesize265  *uint64 `json:"hd_filesize_265"`
	HDBitrate265   *uint64 `json:"hd_bitrate_265"`
	HDWidth265     *uint64 `json:"hd_width_265"`
	HDHeight265    *uint64 `json:"hd_height_265"`
	FHDHash265     string  `json:"fhd_hash_265"`
	FHDFilesize265 *uint64 `json:"fhd_filesize_265"`
	FHDBitrate265  *uint64 `json:"fhd_bitrate_265"`
	FHDWidth265    *uint64 `json:"fhd_width_265"`
	FHDHeight265   *uint64 `json:"fhd_height_265"`
	QHDHash265     string  `json:"qhd_hash_265"`
	QHDFilesize265 *uint64 `json:"qhd_filesize_265"`
	QHDBitrate265  *uint64 `json:"qhd_bitrate_265"`
	QHDWidth265    *uint64 `json:"qhd_width_265"`
	QHDHeight265   *uint64 `json:"qhd_height_265"`

	// MKV（mkv_ 前缀）
	MkvLDHash      string  `json:"mkv_ld_hash"`
	MkvLDFilesize  *uint64 `json:"mkv_ld_filesize"`
	MkvLDBitrate   *uint64 `json:"mkv_ld_bitrate"`
	MkvLDWidth     *uint64 `json:"mkv_ld_width"`
	MkvLDHeight    *uint64 `json:"mkv_ld_height"`
	MkvSDHash      string  `json:"mkv_sd_hash"`
	MkvSDFilesize  *uint64 `json:"mkv_sd_filesize"`
	MkvSDBitrate   *uint64 `json:"mkv_sd_bitrate"`
	MkvSDWidth     *uint64 `json:"mkv_sd_width"`
	MkvSDHeight    *uint64 `json:"mkv_sd_height"`
	MkvHDHash      string  `json:"mkv_hd_hash"`
	MkvHDFilesize  *uint64 `json:"mkv_hd_filesize"`
	MkvHDBitrate   *uint64 `json:"mkv_hd_bitrate"`
	MkvHDWidth     *uint64 `json:"mkv_hd_width"`
	MkvHDHeight    *uint64 `json:"mkv_hd_height"`
	MkvFHDHash     string  `json:"mkv_fhd_hash"`
	MkvFHDFilesize *uint64 `json:"mkv_fhd_filesize"`
	MkvFHDBitrate  *uint64 `json:"mkv_fhd_bitrate"`
	MkvFHDWidth    *uint64 `json:"mkv_fhd_width"`
	MkvFHDHeight   *uint64 `json:"mkv_fhd_height"`
	MkvQHDHash     string  `json:"mkv_qhd_hash"`
	MkvQHDFilesize *uint64 `json:"mkv_qhd_filesize"`
	MkvQHDBitrate  *uint64 `json:"mkv_qhd_bitrate"`
	MkvQHDWidth    *uint64 `json:"mkv_qhd_width"`
	MkvQHDHeight   *uint64 `json:"mkv_qhd_height"`

	// H.264：无后缀字段压平进行（#[serde(flatten)]）。
	videokit.Resolutions

	// Extension 承接行内未映射的 provider 扩展键（对齐 h264.extension）。
	Extension map[string]json.RawMessage `json:"-"`
}
