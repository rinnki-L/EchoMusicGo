package playlist_del

import (
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/domain"
)

// Convert 是纯函数：对齐 playlist_del.rs:40-57。
// cloud_list_id 优先取响应首项，缺失时回退到请求的 list_id。
func Convert(raw []byte, listID uint64) (*domain.LibraryPlaylistChange, *apierr.ApiError) {
	v, apiErr := cloudlist.Decode[wireData](raw)
	if apiErr != nil {
		return nil, apiErr
	}
	items := v.Info
	cloudListID := listID
	var status *uint32
	var code *int64
	if len(items) > 0 {
		first := items[0]
		if first.ListID != nil {
			cloudListID = *first.ListID
		}
		status = first.Status
		code = first.Code
	}
	return &domain.LibraryPlaylistChange{
		UserID:                v.UserID,
		CloudListID:           &cloudListID,
		PreviousTotalRevision: v.PreTotalVer,
		TotalRevision:         v.TotalVer,
		PlaylistCount:         v.ListCount,
		ProviderStatus:        status,
		ResourceCode:          code,
		CoverURL:              nil,
	}, nil
}
