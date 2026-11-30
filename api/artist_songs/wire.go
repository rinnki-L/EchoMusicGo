// Package artist_songs 对应上游 module/artist_audios_new.rs（歌手歌曲）。
package artist_songs

import "encoding/json"

// wire 对齐 artist_audios_new.rs:17 的 Envelope<Value>。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireData 对齐 artist_audios_new.rs:18-24。
type wireData struct {
	Total *uint64    `json:"total"`
	Songs []wireSong `json:"songs"`
}

// wireAuthorBase 对齐 artist_audios_new.rs:25-31。
type wireAuthorBase struct {
	AuthorID   *uint64 `json:"author_id"`
	AuthorName string  `json:"author_name"`
}

// wireAuthor 对齐 artist_audios_new.rs:32-40。
type wireAuthor struct {
	AuthorID   *uint64        `json:"author_id"`
	AuthorName string         `json:"author_name"`
	Base       wireAuthorBase `json:"base"`
}

// wireAudio 对齐 artist_audios_new.rs:57-101。
type wireAudio struct {
	Hash            string  `json:"hash"`
	Hash320         string  `json:"hash_320"`
	HashFlac        string  `json:"hash_flac"`
	HashHigh        string  `json:"hash_high"`
	HashSuper       string  `json:"hash_super"`
	Extname         string  `json:"extname"`
	ExtnameSuper    string  `json:"extname_super"`
	Timelength      *uint64 `json:"timelength"`
	Timelength320   *uint64 `json:"timelength_320"`
	TimelengthFlac  *uint64 `json:"timelength_flac"`
	TimelengthHigh  *uint64 `json:"timelength_high"`
	TimelengthSuper *uint64 `json:"timelength_super"`
	Filesize        *uint64 `json:"filesize"`
	Filesize320     *uint64 `json:"filesize_320"`
	FilesizeFlac    *uint64 `json:"filesize_flac"`
	FilesizeHigh    *uint64 `json:"filesize_high"`
	FilesizeSuper   *uint64 `json:"filesize_super"`
	Bitrate         *uint64 `json:"bitrate"`
	BitrateFlac     *uint64 `json:"bitrate_flac"`
	BitrateHigh     *uint64 `json:"bitrate_high"`
	BitrateSuper    *uint64 `json:"bitrate_super"`
}

// wireAlbum 对齐 artist_audios_new.rs:102-108。
type wireAlbum struct {
	AlbumName string `json:"album_name"`
	Cover     string `json:"cover"`
}

// wireCopyright 对齐 artist_audios_new.rs:109-115。
type wireCopyright struct {
	OldCpy     *uint32 `json:"old_cpy"`
	TransParam any     `json:"trans_param_departed"`
}

// wireGoods 对齐 artist_audios_new.rs:116-120。
type wireGoods struct {
	AudioPayType *uint32 `json:"audio_pay_type"`
}

// wireExtra 对齐 artist_audios_new.rs:121-125。
type wireExtra struct {
	IsOriginal *uint32 `json:"is_original"`
}

// wirePrivilege 对齐 artist_audios_new.rs:126-142。
type wirePrivilege struct {
	Privilege      *uint32 `json:"privilege"`
	Privilege128   *uint32 `json:"privilege_128"`
	Privilege320   *uint32 `json:"privilege_320"`
	PrivilegeFlac  *uint32 `json:"privilege_flac"`
	PrivilegeHigh  *uint32 `json:"privilege_high"`
	PrivilegeSuper *uint32 `json:"privilege_super"`
	FailProcess128 *uint32 `json:"fail_process_128"`
}

// wireSong 对齐 artist_audios_new.rs:143-165。
type wireSong struct {
	AlbumAudioID      string        `json:"album_audio_id"`
	AudioName         string        `json:"audio_name"`
	AlbumID           string        `json:"album_id"`
	Authors           []wireAuthor  `json:"authors"`
	AudioInfo         wireAudio     `json:"audio_info"`
	AlbumInfo         wireAlbum     `json:"album_info"`
	Copyright         wireCopyright `json:"copyright"`
	GoodsInfo         wireGoods     `json:"goods_info"`
	Extra             wireExtra     `json:"extra"`
	PrivilegeDownload wirePrivilege `json:"privilege_download"`
}
