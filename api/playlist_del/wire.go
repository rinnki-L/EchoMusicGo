// wire 字段照抄 playlist_del.rs:18-39 的 Data/Item，容错交给 jsonutil
// （info 是列表：response::list 语义，null/{} → 空）。
package playlist_del

type wireData struct {
	UserID      *uint64    `json:"userid"`
	PreTotalVer *uint64    `json:"pre_total_ver"`
	TotalVer    *uint64    `json:"total_ver"`
	ListCount   *uint64    `json:"list_count"`
	Info        []wireItem `json:"info"`
}

type wireItem struct {
	ListID *uint64 `json:"listid"`
	Status *uint32 `json:"status"`
	Code   *int64  `json:"code"`
}
