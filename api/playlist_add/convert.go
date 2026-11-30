package playlist_add

import (
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/domain"
)

// Convert 是纯函数：对齐 playlist_add.rs:50-62。
// data=null → 零值；嵌套 info 的 status/code 是 provider 事实，不是第二层错误码。
func Convert(raw []byte) (*domain.LibraryPlaylistChange, *apierr.ApiError) {
	v, apiErr := cloudlist.Decode[wireData](raw)
	if apiErr != nil {
		return nil, apiErr
	}
	var info *wireInfo
	if v.Info != nil {
		info = v.Info
	}
	return &domain.LibraryPlaylistChange{
		UserID:                v.UserID,
		CloudListID:           pick(info, func(i *wireInfo) *uint64 { return i.ListID }),
		PreviousTotalRevision: v.PreTotalVer,
		TotalRevision:         v.TotalVer,
		PlaylistCount:         v.ListCount,
		ProviderStatus:        pick(info, func(i *wireInfo) *uint32 { return i.Status }),
		ResourceCode:          pick(info, func(i *wireInfo) *int64 { return i.Code }),
		// 创建/收藏没有封面回填（playlist_add.rs:60 cover_url: None）。
		CoverURL: nil,
	}, nil
}

func pick[T any](info *wireInfo, field func(*wireInfo) T) (zero T) {
	if info == nil {
		return zero
	}
	return field(info)
}
