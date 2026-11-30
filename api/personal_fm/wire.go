// Package personal_fm 对应上游 module/personal_fm.rs（私人 FM）。
package personal_fm

import "encoding/json"

// wire 对齐 personal_fm.rs:67-75。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireData 对齐 personal_fm.rs:76-84（extension 是 flatten 的剩余键）。
type wireData struct {
	SongList []json.RawMessage `json:"song_list"`
	CurMark  string            `json:"cur_mark"`
}

// wireFmSong 对齐 personal_fm.rs:85-105。
type wireFmSong struct {
	MixSongID        string        `json:"mixsongid"`
	AuthorName       string        `json:"author_name"`
	CurMark          string        `json:"cur_mark"`
	RecSongInfo      wireRecommend `json:"rec_song_info"`
	RelateGoods      []wireGood    `json:"relate_goods"`
	ClimaxStartTime  *uint64       `json:"climax_start_time"`
	ClimaxEndTime    *uint64       `json:"climax_end_time"`
	ClimaxTimelength *uint64       `json:"climax_timelength"`
}

// wireRecommend 对齐 personal_fm.rs:106-118。
type wireRecommend struct {
	RecDesc     string `json:"rec_desc"`
	RecDesc2    string `json:"rec_desc2"`
	SimilarDesc string `json:"similar_desc"`
	AlgPath     string `json:"alg_path"`
	CurMark     string `json:"cur_mark"`
}

// wireGood 对齐 personal_fm.rs:119-137。
type wireGood struct {
	Quality     string       `json:"quality"`
	Hash        *string      `json:"hash"`
	AlbumName   string       `json:"albumname"`
	Privilege   *uint32      `json:"privilege"`
	PayType     *uint32      `json:"pay_type"`
	FailProcess *uint32      `json:"fail_process"`
	Status      *uint32      `json:"status"`
	Info        wireGoodInfo `json:"info"`
}

// wireGoodInfo 对齐 personal_fm.rs:138-148。
type wireGoodInfo struct {
	Filesize *uint64 `json:"filesize"`
	Duration *uint64 `json:"duration"`
	Bitrate  *uint64 `json:"bitrate"`
	Extname  *string `json:"extname"`
}

// fmSongKeys 对齐 personal_fm.rs:235-292 drop_consumed_keys 的 flat 键表。
var fmSongKeys = []string{
	"album_audio_id", "mixsongid", "album_id", "hash", "songname", "album_name",
	"time_length", "sizable_cover", "privilege", "relate_goods", "singerinfo",
	"songid", "author_name", "ori_audio_name", "official_songname", "suffix_audio_name",
	"album_audio_remark", "filename", "language", "publish_date", "is_publish",
	"is_original", "has_accompany", "pay_type", "fail_process", "old_cpy",
	"hash_128", "hash_192", "hash_320", "hash_flac", "hash_ape", "hash_other",
	"filesize_128", "filesize_192", "filesize_320", "filesize_flac", "filesize_ape",
	"filesize_other", "timelength_320", "bitrate", "extname", "mv_hash", "mv_type",
	"tags", "ips_tags", "rec_copy_write", "rec_sub_copy_write", "rank_label",
	"cur_mark", "climax_start_time", "climax_end_time", "climax_timelength",
}

// recSongInfoKeys 对齐 personal_fm.rs:224-234。
var recSongInfoKeys = []string{"rec_desc", "rec_desc2", "similar_desc", "alg_path", "cur_mark"}
