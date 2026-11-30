package playlist_update

import "probe/apierr"

// Kind 对齐上游 module/playlist_sort.rs:11-25 的 owned/collected；
// 上游 Query 用 #[serde(default = "owned")]，Go 的零值 "" 同样按 owned 处理。
type Kind string

const (
	KindOwned     Kind = "owned"
	KindCollected Kind = "collected"
)

// Wire 对齐 playlist_sort.rs:21-26：owned=0，collected=1。
func (k Kind) Wire() (uint32, *apierr.ApiError) {
	switch k {
	case "", KindOwned:
		return 0, nil
	case KindCollected:
		return 1, nil
	default:
		return 0, apierr.New(apierr.KindInput, "歌单类型无效")
	}
}
