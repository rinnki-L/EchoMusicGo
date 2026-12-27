// Package kmr_audio_mv 对应上游 crates/echo-api/src/module/kmr_audio_mv.rs：
// 歌曲（album_audio_id）对应的 MV 列表（openapi 网关，kmr 接口）。
// 每行带 is_publish/is_ugc/is_short/is_other/__status 事实，用于判断该 MV
// 是否可作为音频回退（audio_fallback_eligible）。
package kmr_audio_mv

import (
	"encoding/json"
)

// wireRow 对齐 kmr_audio_mv.rs:19-83（H.264/H.265/MKV 为嵌套对象）。
type wireRow struct {
	IsPublish       *uint32 `json:"is_publish"`
	IsUgc           *uint32 `json:"is_ugc"`
	IsShort         *uint32 `json:"is_short"`
	IsOther         *uint32 `json:"is_other"`
	RowStatus       *uint32 `json:"__status"`
	VideoID         *uint64 `json:"video_id"`
	AlbumAudioID    *uint64 `json:"album_audio_id"`
	MvName          string  `json:"mv_name"`
	Singer          string  `json:"singer"`
	Hdpic           string  `json:"hdpic"`
	Desc            string  `json:"desc"`
	PublishTime     string  `json:"publish_time"`
	Duration        *uint64 `json:"duration"`
	PlayTimes       *uint64 `json:"play_times"`
	CollectionTotal *uint64 `json:"collection_total"`
	DownloadTotal   *uint64 `json:"download_total"`
	IsRecommend     *uint32 `json:"is_recommend"`
	Remark          string  `json:"remark"`
	Authors         any     `json:"authors"`
	Tags            any     `json:"tags"`
	H264            any     `json:"h264"`
	H265            any     `json:"h265"`
	Mkv             any     `json:"mkv"`

	Extension map[string]json.RawMessage `json:"-"`
}
