// wire 字段照抄 playlist_tracks_sort.rs:26-51 的 Data/Item。
package playlist_tracks_sort

type wireData struct {
	UserID     *uint64    `json:"userid"`
	ListID     *uint64    `json:"listid"`
	Status     *uint32    `json:"status"`
	PreListVer *uint64    `json:"pre_list_ver"`
	ListVer    *uint64    `json:"list_ver"`
	Count      *uint64    `json:"count"`
	Info       []wireItem `json:"info"`
}

type wireItem struct {
	Sort   *uint32 `json:"sort"`
	FileID *uint64 `json:"fileid"`
	Code   *int64  `json:"code"`
}
