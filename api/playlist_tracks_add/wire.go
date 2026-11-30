// wire 字段照抄 playlist_tracks_add.rs:26-54 的 Data/Item。
package playlist_tracks_add

import "encoding/json"

type wireData struct {
	UserID     *uint64    `json:"userid"`
	ListID     *uint64    `json:"listid"`
	Status     *uint32    `json:"status"`
	PreListVer *uint64    `json:"pre_list_ver"`
	ListVer    *uint64    `json:"list_ver"`
	Count      *uint64    `json:"count"`
	Info       []wireItem `json:"info"`
	// DelFileIDs 保持原始 JSON：替换元数据缺失是未知，绝不是写失败。
	DelFileIDs json.RawMessage `json:"del_fileids"`
}

type wireItem struct {
	FileID    *uint64 `json:"fileid"`
	MixSongID *uint64 `json:"mixsongid"`
	Code      *int64  `json:"code"`
}
