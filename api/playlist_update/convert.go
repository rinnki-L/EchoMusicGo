package playlist_update

import (
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/domain"
)

// Convert 是纯函数：对齐 playlist_update.rs:49-65。
// pic 非空才回填 cover_url（domain::cover_url 替换 {size}）。
func Convert(raw []byte) (*domain.LibraryPlaylistChange, *apierr.ApiError) {
	v, apiErr := cloudlist.Decode[wireData](raw)
	if apiErr != nil {
		return nil, apiErr
	}
	var (
		cloudListID  *uint64
		providerStat *uint32
		resourceCode *int64
		coverURL     *string
	)
	if v.Info != nil {
		cloudListID = v.Info.ListID
		providerStat = v.Info.Status
		resourceCode = v.Info.Code
		if v.Info.Pic != "" {
			url := domain.CoverURL(v.Info.Pic)
			coverURL = &url
		}
	}
	return &domain.LibraryPlaylistChange{
		UserID:                v.UserID,
		CloudListID:           cloudListID,
		PreviousTotalRevision: v.PreTotalVer,
		TotalRevision:         v.TotalVer,
		PlaylistCount:         v.ListCount,
		ProviderStatus:        providerStat,
		ResourceCode:          resourceCode,
		CoverURL:              coverURL,
	}, nil
}
