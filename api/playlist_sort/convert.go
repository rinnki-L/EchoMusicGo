package playlist_sort

import (
	"probe/api/cloudlist"
	"probe/apierr"
)

// Convert 是纯函数：对齐 playlist_sort.rs:94-117。
// 逐项把 wire 的 type/sort 映射成 Kind/position，保留原始 kind_code 与 resource_code。
func Convert(raw []byte) (*LibraryOrderChange, *apierr.ApiError) {
	v, apiErr := cloudlist.Decode[wireData](raw)
	if apiErr != nil {
		return nil, apiErr
	}
	positions := make([]LibraryPosition, 0, len(v.Info))
	for _, item := range v.Info {
		positions = append(positions, LibraryPosition{
			CloudListID:  item.ListID,
			Kind:         kindName(item.Type),
			KindCode:     item.Type,
			Position:     item.Sort,
			ResourceCode: item.Code,
		})
	}
	return &LibraryOrderChange{
		UserID:                v.UserID,
		PreviousTotalRevision: v.PreTotalVer,
		TotalRevision:         v.TotalVer,
		PlaylistCount:         v.ListCount,
		Positions:             positions,
	}, nil
}

// kindName 对齐 playlist_sort.rs:106-113：0→owned，1→collected，其它→None。
func kindName(code *uint32) *string {
	if code == nil {
		return nil
	}
	var name string
	switch *code {
	case 0:
		name = "owned"
	case 1:
		name = "collected"
	default:
		return nil
	}
	return &name
}
