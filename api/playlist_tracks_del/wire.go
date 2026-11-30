// wire 字段照抄 playlist_tracks_del.rs:18-32 的 Data（无 info 列表）。
package playlist_tracks_del

type wireData struct {
	UserID     *uint64 `json:"userid"`
	ListID     *uint64 `json:"listid"`
	Status     *uint32 `json:"status"`
	PreListVer *uint64 `json:"pre_list_ver"`
	ListVer    *uint64 `json:"list_ver"`
	Count      *uint64 `json:"count"`
}
