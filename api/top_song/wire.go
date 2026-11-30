// Package top_song 对应上游 module/top_song.rs（新歌推荐）。
package top_song

import "encoding/json"

// wire 对齐 top_song.rs:13-23（total/data 在信封顶层）。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Total     *uint64         `json:"total"`
	Data      json.RawMessage `json:"data"`
}

// wireSong 对齐 top_song.rs:24-170。
type wireSong struct {
	AlbumAudioID      string       `json:"album_audio_id"`
	AlbumID           string       `json:"album_id"`
	AudioID           *uint64      `json:"audio_id"`
	Hash              string       `json:"hash"`
	Songname          string       `json:"songname"`
	AlbumName         string       `json:"album_name"`
	AlbumSizableCover string       `json:"album_sizable_cover"`
	Filename          string       `json:"filename"`
	AlbumAudioRemark  string       `json:"album_audio_remark"`
	RecommendReason   string       `json:"recommend_reason"`
	PublishDate       string       `json:"publish_date"`
	Authors           []wireAuthor `json:"authors"`
	TransParam        any          `json:"trans_param"`
	Privilege         *uint32      `json:"privilege"`
	PayType           *uint32      `json:"pay_type"`
	OldCpy            *uint32      `json:"old_cpy"`
	FailProcess       *uint32      `json:"fail_process"`
	HasObbligato      *uint32      `json:"has_obbligato"`
	Timelength        *uint64      `json:"timelength"`
	Bitrate           *uint64      `json:"bitrate"`
	BitrateFlac       *uint64      `json:"bitrate_flac"`
	BitrateHigh       *uint64      `json:"bitrate_high"`
	BitrateSuper      *uint64      `json:"bitrate_super"`
	Extname           string       `json:"extname"`
	ExtnameSuper      string       `json:"extname_super"`
	VideoHash         string       `json:"video_hash"`
	VideoID           *uint64      `json:"video_id"`
	VideoTrack        *uint32      `json:"video_track"`
	VideoTimelength   *uint64      `json:"video_timelength"`
	VideoFilesize     *uint64      `json:"video_filesize"`
	Remarks           []wireRemark `json:"remarks"`
	RankID            string       `json:"rank_id"`
	Issue             string       `json:"issue"`
	RankCID           *uint64      `json:"rank_cid"`
	Sort              *int64       `json:"sort"`
	LastSort          *int64       `json:"last_sort"`
	Offset            *int64       `json:"offset"`
	Hash128           string       `json:"hash_128"`
	Filesize128       *uint64      `json:"filesize_128"`
	Timelength128     *uint64      `json:"timelength_128"`
	Privilege128      *uint32      `json:"privilege_128"`
	PayType128        *uint32      `json:"pay_type_128"`
	FailProcess128    *uint32      `json:"fail_process_128"`
	Status128         *uint32      `json:"status_128"`
	Hash320           string       `json:"hash_320"`
	Filesize320       *uint64      `json:"filesize_320"`
	Timelength320     *uint64      `json:"timelength_320"`
	Privilege320      *uint32      `json:"privilege_320"`
	PayType320        *uint32      `json:"pay_type_320"`
	FailProcess320    *uint32      `json:"fail_process_320"`
	Status320         *uint32      `json:"status_320"`
	HashFlac          string       `json:"hash_flac"`
	FilesizeFlac      *uint64      `json:"filesize_flac"`
	TimelengthFlac    *uint64      `json:"timelength_flac"`
	PrivilegeFlac     *uint32      `json:"privilege_flac"`
	PayTypeFlac       *uint32      `json:"pay_type_flac"`
	FailProcessFlac   *uint32      `json:"fail_process_flac"`
	StatusFlac        *uint32      `json:"status_flac"`
	HashHigh          string       `json:"hash_high"`
	FilesizeHigh      *uint64      `json:"filesize_high"`
	TimelengthHigh    *uint64      `json:"timelength_high"`
	PrivilegeHigh     *uint32      `json:"privilege_high"`
	PayTypeHigh       *uint32      `json:"pay_type_high"`
	FailProcessHigh   *uint32      `json:"fail_process_high"`
	StatusHigh        *uint32      `json:"status_high"`
	HashSuper         string       `json:"hash_super"`
	FilesizeSuper     *uint64      `json:"filesize_super"`
	TimelengthSuper   *uint64      `json:"timelength_super"`
	PrivilegeSuper    *uint32      `json:"privilege_super"`
	PayTypeSuper      *uint32      `json:"pay_type_super"`
	FailProcessSuper  *uint32      `json:"fail_process_super"`
	StatusSuper       *uint32      `json:"status_super"`
}

// wireAuthor 对齐 top_song.rs:171-181。
type wireAuthor struct {
	AuthorID      *uint64 `json:"author_id"`
	AuthorName    string  `json:"author_name"`
	SizableAvatar string  `json:"sizable_avatar"`
	IsPublish     *uint32 `json:"is_publish"`
}

// wireRemark 对齐 top_song.rs:182-192。
type wireRemark struct {
	RelAlbumAudioID *uint64 `json:"rel_album_audio_id"`
	RemarkType      *uint32 `json:"remark_type"`
	Remark          string  `json:"remark"`
	IsDefaultAlias  *uint32 `json:"is_defaut_alias"`
}
