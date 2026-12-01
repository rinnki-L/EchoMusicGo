package playlist_sort

// LibraryOrderChange 对齐 playlist_sort.rs:40-47 的 LibraryOrderChange。
// 歌单库顺序（区别于曲目顺序）：owned/collected 两类歌单各自的 position 独立保留。
type LibraryOrderChange struct {
	UserID                *uint64           `json:"user_id"`
	PreviousTotalRevision *uint64           `json:"previous_total_revision"`
	TotalRevision         *uint64           `json:"total_revision"`
	PlaylistCount         *uint64           `json:"playlist_count"`
	Positions             []LibraryPosition `json:"positions"`
}

// LibraryPosition 对齐 playlist_sort.rs:48-55 的 LibraryPosition。
// Kind 是 kind 的字符串形态（owned/collected）；KindCode 是原始数字码。
type LibraryPosition struct {
	CloudListID  *uint64 `json:"cloud_list_id"`
	Kind         *string `json:"kind"`
	KindCode     *uint32 `json:"kind_code"`
	Position     *uint32 `json:"position"`
	ResourceCode *int64  `json:"resource_code"`
}
