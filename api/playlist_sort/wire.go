// Package playlist_sort 对应上游 crates/echo-api/src/module/playlist_sort.rs：
// 歌单库顺序（不同于曲目顺序）。逐字移植 cloudlist 加密传输与可选 ID/位置解码。
package playlist_sort

// wireData 对齐 playlist_sort.rs:56-68 的 Data。
type wireData struct {
	UserID      *uint64    `json:"userid"`
	PreTotalVer *uint64    `json:"pre_total_ver"`
	TotalVer    *uint64    `json:"total_ver"`
	ListCount   *uint64    `json:"list_count"`
	Info        []wireItem `json:"info"`
}

// wireItem 对齐 playlist_sort.rs:69-79 的 Item。
type wireItem struct {
	ListID *uint64 `json:"listid"`
	Type   *uint32 `json:"type"`
	Sort   *uint32 `json:"sort"`
	Code   *int64  `json:"code"`
}
