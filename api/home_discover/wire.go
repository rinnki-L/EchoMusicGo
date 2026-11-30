// Package home_discover 对应上游 module/home_discover.rs（首页歌曲推荐）。
package home_discover

import "encoding/json"

// wire 对齐 home_discover.rs:17-25（errcode 拼写）。
type wire struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

// wireData 对齐 home_discover.rs:26-30。
type wireData struct {
	Items []json.RawMessage `json:"items"`
}

// wireItem 对齐 home_discover.rs:55-65。
type wireItem struct {
	ItemID   string       `json:"item_id"`
	AlgPath  string       `json:"alg_path"`
	Extra    *wireExtra   `json:"extra"`
	SongInfo wireSongInfo `json:"song_info"`
}

// wireExtra 对齐 home_discover.rs:66-70。
type wireExtra struct {
	StartTime string `json:"start_time"`
}

// wireSongInfo 对齐 home_discover.rs:71-117。
type wireSongInfo struct {
	MixSongID      string  `json:"mixsongid"`
	AlbumAudioID   *uint64 `json:"album_audio_id"`
	AudioID        *uint64 `json:"audio_id"`
	OriAlbumID     *uint64 `json:"ori_album_id"`
	AlbumName      string  `json:"album_name"`
	AlbumCover     string  `json:"album_cover"`
	Songname       string  `json:"songname"`
	AuthorName     string  `json:"author_name"`
	Privilege      *uint32 `json:"privilege"`
	PayType        *uint32 `json:"pay_type"`
	FailProcess    *uint32 `json:"fail_process"`
	HasObbligato   *uint32 `json:"has_obbligato"`
	Hash128        string  `json:"hash_128"`
	Hash320        string  `json:"hash_320"`
	HashFlac       string  `json:"hash_flac"`
	Filesize128    *uint64 `json:"filesize_128"`
	Filesize320    *uint64 `json:"filesize_320"`
	FilesizeFlac   *uint64 `json:"filesize_flac"`
	Timelength128  *uint64 `json:"timelength_128"`
	Timelength320  *uint64 `json:"timelength_320"`
	TimelengthFlac *uint64 `json:"timelength_flac"`
	TransParam     any     `json:"trans_param"`
}

// songInfoKeys 对齐 home_discover.rs:120-142 的 SONG_INFO_KEYS。
var songInfoKeys = []string{
	"mixsongid", "album_audio_id", "audio_id", "album_name", "album_cover",
	"ori_album_id", "songname", "author_name", "privilege", "pay_type",
	"fail_process", "has_obbligato", "hash_128", "hash_320", "hash_flac",
	"filesize_128", "filesize_320", "filesize_flac",
	"timelength_128", "timelength_320", "timelength_flac",
}
