// Package playlist_track_all_new 对应上游
// crates/echo-api/src/module/playlist_track_all_new.rs，实现云歌单曲目端点。
// wire 字段照抄上游响应，容错交给 jsonutil。
package playlist_track_all_new

// 信封用 jsonutil.Envelope[any]（对齐 playlist_track_all_new.rs:11 Wire，
// status/error_code 严格解码，data 保留原始 IR）。

type wireData struct {
	PageSize *uint64 `json:"pagesize"`
	Count    *uint64 `json:"count"`
	Page     *uint32 `json:"page"`
	Info     any     `json:"info"`
	UserID   *uint64 `json:"userid"`
	ListVer  *uint64 `json:"list_ver"`
	ListID   *uint64 `json:"listid"`
}

// wireSong 对齐 playlist_track_all_new.rs:29-65。
// privilege 用 media_privilege（与公开歌单的 privilege 不同）。
// 扁平增强字段由 wireFacts 承载（#[serde(flatten)]）。
type wireSong struct {
	MixSongID      string       `json:"mixsongid"`
	Hash           string       `json:"hash"`
	Name           string       `json:"name"`
	TimeLen        *uint64      `json:"timelen"`
	AlbumInfo      wireAlbum    `json:"albuminfo"`
	AlbumID        string       `json:"album_id"`
	SingerInfo     []wireSinger `json:"singerinfo"`
	Cover          string       `json:"cover"`
	MediaPrivilege *uint32      `json:"media_privilege"`
	FileID         *uint64      `json:"fileid"`
	Sort           *int64       `json:"sort"`
	FSort          *int64       `json:"fsort"`
	CollectTime    *uint64      `json:"collecttime"`
	MediaPayType   *uint32      `json:"media_pay_type"`
	MediaFailProc  *uint32      `json:"media_fail_process"`
	IsPublish      *uint32      `json:"is_publish"`
	wireFacts
}

type wireAlbum struct {
	ID   *uint64 `json:"id"`
	Name string  `json:"name"`
}

type wireSinger struct {
	ID      *uint64 `json:"id"`
	Name    string  `json:"name"`
	Avatar  *string `json:"avatar"`
	Publish *uint32 `json:"publish"`
}
