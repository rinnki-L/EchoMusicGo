// wire 字段照抄 playlist_add.rs:28-49 的 Data/Info，容错交给 jsonutil
// （指针字段对应上游 response::optional）。
package playlist_add

type wireData struct {
	UserID      *uint64   `json:"userid"`
	PreTotalVer *uint64   `json:"pre_total_ver"`
	TotalVer    *uint64   `json:"total_ver"`
	ListCount   *uint64   `json:"list_count"`
	Info        *wireInfo `json:"info"`
}

type wireInfo struct {
	ListID *uint64 `json:"listid"`
	Status *uint32 `json:"status"`
	Code   *int64  `json:"code"`
}
