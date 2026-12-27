// Package album_audios 实现专辑「联合」详情端点（上游 module/album_audios.rs）：
// 一次返回专辑资料增强（时长/标签/曲风/评分/动态封面）、曲目分页与碟数。
package album_audios

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireRoot 对齐 album_audios.rs:15-59：data 是同时含 album_info 与 song_data 的对象。
type wireRoot struct {
	AlbumInfo json.RawMessage `json:"album_info"`
	SongData  json.RawMessage `json:"song_data"`
}

// wireAlbumExtra 只解 album_audios 需要、album_detail 单端点未带的增强字段。
type wireAlbumExtra struct {
	Dycover               json.RawMessage `json:"dycover"`
	AlbumTags             []wireTag       `json:"album_tags"`
	StyleTag              json.RawMessage `json:"style_tag"`
	ShortIntroV2          json.RawMessage `json:"short_intro_v2"`
	GradeCount            *uint64         `json:"grade_count"`
	Grade                 json.RawMessage `json:"grade"`
	AlbumAudiosTimelength *uint64         `json:"album_audios_timelength"`
}

type wireTag struct {
	Desc string  `json:"desc"`
	Type *uint64 `json:"type"`
}

type wireDycover struct {
	H264URL       string   `json:"h264_url"`
	H264BackupURL []string `json:"h264_backup_url"`
}

type wireSongData struct {
	Extra struct {
		DiscCnt *uint32 `json:"disc_cnt"`
	} `json:"extra"`
}
