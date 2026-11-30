// Package rank_audio 对应上游 module/rank_audio.rs（排行榜歌曲）。
package rank_audio

import "encoding/json"

// wire 对齐 rank_audio.rs:19 的 Envelope<Value>。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireData 对齐 rank_audio.rs:20-26。
type wireData struct {
	Total    *uint64    `json:"total"`
	SongList []wireSong `json:"songlist"`
}

// wireSong 对齐 rank_audio.rs:27-65。
type wireSong struct {
	AlbumAudioID      string             `json:"album_audio_id"`
	AlbumID           string             `json:"album_id"`
	AudioID           *uint64            `json:"audio_id"`
	Songname          string             `json:"songname"`
	Authors           []wireAuthor       `json:"authors"`
	AudioInfo         wireAudio          `json:"audio_info"`
	AlbumInfo         wireAlbum          `json:"album_info"`
	PrivilegeDownload map[string]*uint32 `json:"privilege_download"`
	UserDownload      map[string]*uint32 `json:"user_download"`
	TransParam        any                `json:"trans_param"`
	Deprecated        wireDeprecated     `json:"deprecated"`
	Business          wireBusiness       `json:"business"`
	MvData            []wireMv           `json:"mvdata"`
	VideoInfo         wireVideo          `json:"video_info"`
	Remarks           []wireRemark       `json:"remarks"`
	RankCID           *uint64            `json:"rank_cid"`
	IsPublish         *uint32            `json:"is_publish"`
	HasObbligato      *uint32            `json:"has_obbligato"`
}

// wireAuthor 对齐 rank_audio.rs:66-74。
type wireAuthor struct {
	AuthorID      *uint64 `json:"author_id"`
	AuthorName    string  `json:"author_name"`
	SizableAvatar string  `json:"sizable_avatar"`
}

// wireAudio 对齐 rank_audio.rs:75-119。
type wireAudio struct {
	Hash128       string  `json:"hash_128"`
	Duration128   *uint64 `json:"duration_128"`
	Filesize128   *uint64 `json:"filesize_128"`
	Bitrate       *uint64 `json:"bitrate"`
	Extname       string  `json:"extname"`
	Hash320       string  `json:"hash_320"`
	Duration320   *uint64 `json:"duration_320"`
	Filesize320   *uint64 `json:"filesize_320"`
	HashFlac      string  `json:"hash_flac"`
	DurationFlac  *uint64 `json:"duration_flac"`
	FilesizeFlac  *uint64 `json:"filesize_flac"`
	BitrateFlac   *uint64 `json:"bitrate_flac"`
	HashHigh      string  `json:"hash_high"`
	DurationHigh  *uint64 `json:"duration_high"`
	FilesizeHigh  *uint64 `json:"filesize_high"`
	BitrateHigh   *uint64 `json:"bitrate_high"`
	HashSuper     string  `json:"hash_super"`
	DurationSuper *uint64 `json:"duration_super"`
	FilesizeSuper *uint64 `json:"filesize_super"`
	BitrateSuper  *uint64 `json:"bitrate_super"`
	ExtnameSuper  string  `json:"extname_super"`
}

// wireAlbum 对齐 rank_audio.rs:120-126。
type wireAlbum struct {
	AlbumName    string `json:"album_name"`
	SizableCover string `json:"sizable_cover"`
}

// wireDeprecated 对齐 rank_audio.rs:127-143。
type wireDeprecated struct {
	PayType      *uint32 `json:"pay_type"`
	OldCpy       *uint32 `json:"old_cpy"`
	PayType128   *uint32 `json:"pay_type_128"`
	PayType320   *uint32 `json:"pay_type_320"`
	PayTypeFlac  *uint32 `json:"pay_type_flac"`
	PayTypeHigh  *uint32 `json:"pay_type_high"`
	PayTypeSuper *uint32 `json:"pay_type_super"`
}

// wireMv 对齐 rank_audio.rs:144-154。
type wireMv struct {
	ID   string  `json:"id"`
	Hash string  `json:"hash"`
	Typ  *uint32 `json:"typ"`
	Trk  string  `json:"trk"`
}

// wireVideo 对齐 rank_audio.rs:155-167。
type wireVideo struct {
	VideoID         *uint64 `json:"video_id"`
	VideoHash       string  `json:"video_hash"`
	VideoTimelength *uint64 `json:"video_timelength"`
	VideoFilesize   *uint64 `json:"video_filesize"`
	VideoTrack      *uint32 `json:"video_track"`
}

// wireRemark 对齐 rank_audio.rs:168-177。
type wireRemark struct {
	RelAlbumAudioID *uint64 `json:"rel_album_audio_id"`
	Remark          string  `json:"remark"`
	Kind            *uint32 `json:"type"`
}

// wireBusiness 对齐 rank_audio.rs:178-202。
type wireBusiness struct {
	Filename          string `json:"filename"`
	AlbumAudioRemark  string `json:"album_audio_remark"`
	RecommendReason   string `json:"recommend_reason"`
	RankID            string `json:"rank_id"`
	Issue             string `json:"issue"`
	Sort              *int64 `json:"sort"`
	LastSort          *int64 `json:"last_sort"`
	OriginalIndex     *int64 `json:"original_index"`
	LastOriginalIndex *int64 `json:"last_original_index"`
	Offset            *int64 `json:"offset"`
	RankIDPublishDate string `json:"rank_id_publish_date"`
}
