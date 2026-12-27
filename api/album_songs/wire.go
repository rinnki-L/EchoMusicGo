package album_songs

import "encoding/json"

// wire 对齐 album_songs.rs:17-27（status/error_code 走 scalar，data/extra 宽容）。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
	Extra     wireExtra       `json:"extra"`
}

type wireExtra struct {
	DiscCount *uint32 `json:"disc_cnt"`
}

// wireData 对齐 album_songs.rs:28-34。song_list 是上游 serde alias，album_audios
// 的联合响应用的是 song_list；两者都接受，convert 里合并。
type wireData struct {
	Total    *uint64    `json:"total"`
	Songs    []wireSong `json:"songs"`
	SongList []wireSong `json:"song_list"`
}

// wireSong 对齐 album_songs.rs:40-58。
type wireSong struct {
	Base       wireBase       `json:"base"`
	AudioInfo  wireAudio      `json:"audio_info"`
	AlbumInfo  wireAlbum      `json:"album_info"`
	Authors    []wireAuthor   `json:"authors"`
	Copyright  wireCopyright  `json:"copyright"`
	Deprecated wireDeprecated `json:"deprecated"`
	TransParam any            `json:"trans_param"`
	Extend     wireExtend     `json:"extend"`
}

// wireDeprecated 对齐 album_songs.rs:59-65。
type wireDeprecated struct {
	PayType *uint32 `json:"pay_type"`
	OldCpy  *uint32 `json:"old_cpy"`
}

// wireBase 对齐 album_songs.rs:66-74。
type wireBase struct {
	AlbumID      string `json:"album_id"`
	AlbumAudioID string `json:"album_audio_id"`
	AudioName    string `json:"audio_name"`
}

// wireAudio 对齐 album_songs.rs:75-123。
type wireAudio struct {
	Hash          string  `json:"hash"`
	Hash128       string  `json:"hash_128"`
	Hash320       string  `json:"hash_320"`
	HashFlac      string  `json:"hash_flac"`
	HashHigh      string  `json:"hash_high"`
	HashSuper     string  `json:"hash_super"`
	Extname       string  `json:"extname"`
	ExtnameSuper  string  `json:"extname_super"`
	Duration      *uint64 `json:"duration"`
	Duration128   *uint64 `json:"duration_128"`
	Duration320   *uint64 `json:"duration_320"`
	DurationFlac  *uint64 `json:"duration_flac"`
	DurationHigh  *uint64 `json:"duration_high"`
	DurationSuper *uint64 `json:"duration_super"`
	Filesize128   *uint64 `json:"filesize_128"`
	Filesize320   *uint64 `json:"filesize_320"`
	FilesizeFlac  *uint64 `json:"filesize_flac"`
	FilesizeHigh  *uint64 `json:"filesize_high"`
	FilesizeSuper *uint64 `json:"filesize_super"`
	Bitrate       *uint64 `json:"bitrate"`
	BitrateFlac   *uint64 `json:"bitrate_flac"`
	BitrateHigh   *uint64 `json:"bitrate_high"`
	BitrateSuper  *uint64 `json:"bitrate_super"`
}

// wireAlbum 对齐 album_songs.rs:124-130。
type wireAlbum struct {
	AlbumName string `json:"album_name"`
	Cover     string `json:"cover"`
}

// wireAuthor 对齐 album_songs.rs:131-137。
type wireAuthor struct {
	AuthorID   *uint64 `json:"author_id"`
	AuthorName string  `json:"author_name"`
}

// wireCopyright 对齐 album_songs.rs:138-148。
type wireCopyright struct {
	Privilege     *uint32 `json:"privilege"`
	Privilege128  *uint32 `json:"privilege_128"`
	Privilege320  *uint32 `json:"privilege_320"`
	PrivilegeFlac *uint32 `json:"privilege_flac"`
}

// wireExtend 对齐 album_songs.rs:149-157。
type wireExtend struct {
	Disc         *uint32 `json:"disc"`
	Sort         *uint32 `json:"sort"`
	HasObbligato *uint32 `json:"has_obbligato"`
}
