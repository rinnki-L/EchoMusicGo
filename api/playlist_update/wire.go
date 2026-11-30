// wire 字段照抄 playlist_update.rs:25-48 的 Data/Info，容错交给 jsonutil。
package playlist_update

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
	// Pic 是 response::text（宽容）：坏形态落空串。
	Pic string `json:"pic"`
}
