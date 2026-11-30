// wire 字段照抄 user_history.rs:53-119：status/error_code 严格解码，
// 文本字段按 response::text（宽容），可选字段按 response::optional。
package user_history

type wireData struct {
	UserID  string  `json:"userid"`
	BP      *string `json:"bp"`
	HasMore *bool   `json:"has_more"`
	Songs   any     `json:"songs"`
}

type wireRow struct {
	Mxid string        `json:"mxid"`
	Ot   *uint64       `json:"ot"`
	Pc   *uint64       `json:"pc"`
	Info *wireSongInfo `json:"info"`
}

type wireSongInfo struct {
	Name       string         `json:"name"`
	Singername string         `json:"singername"`
	Hash       string         `json:"hash"`
	Timelen    *uint64        `json:"timelen"`
	Bitrate    *uint64        `json:"bitrate"`
	Cover      *string        `json:"cover"`
	Mixsongid  string         `json:"mixsongid"`
	AlbumID    *string        `json:"album_id"`
	AudioID    *string        `json:"audio_id"`
	Albuminfo  *wireAlbumInfo `json:"albuminfo"`
}

type wireAlbumInfo struct {
	Name string `json:"name"`
}
