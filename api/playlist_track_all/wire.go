// Package playlist_track_all 对应上游
// crates/echo-api/src/module/playlist_track_all.rs，实现公开歌单曲目端点。
// wire 字段照抄上游响应，容错交给 jsonutil。
package playlist_track_all

// 信封用 jsonutil.Envelope[any]（对齐 playlist_track_all.rs:13 Wire）。

type wireData struct {
	Count *uint64    `json:"count"`
	Songs []wireSong `json:"songs"`
}

// wireSong 对齐 playlist_track_all.rs:21-55。
// privilege 是公开歌单字段（与云歌单的 media_privilege 不同）。
type wireSong struct {
	MixSongID   string       `json:"mixsongid"`
	Hash        string       `json:"hash"`
	Name        string       `json:"name"`
	TimeLen     *uint64      `json:"timelen"`
	AlbumID     string       `json:"album_id"`
	AlbumInfo   wireAlbum    `json:"albuminfo"`
	SingerInfo  []wireSinger `json:"singerinfo"`
	Cover       string       `json:"cover"`
	Privilege   *uint32      `json:"privilege"`
	FileID      *uint64      `json:"fileid"`
	Sort        *int64       `json:"sort"`
	CollectTime *uint64      `json:"collecttime"`
	wireFacts
	RelateGoods   *[]wireRelated `json:"relate_goods"`
	Download      *[]wireDownload `json:"download"`
	HasObbligato  *uint32        `json:"has_obbligato"`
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

type wireRelated struct {
	Hash      string  `json:"hash"`
	Size      *uint64 `json:"size"`
	Bitrate   *uint64 `json:"bitrate"`
	Privilege *uint32 `json:"privilege"`
	Level     *uint32 `json:"level"`
}

type wireDownload struct {
	Hash        string  `json:"hash"`
	Status      *uint32 `json:"status"`
	PayType     *uint32 `json:"pay_type"`
	FailProcess *uint32 `json:"fail_process"`
}
