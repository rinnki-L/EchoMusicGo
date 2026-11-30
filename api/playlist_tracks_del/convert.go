package playlist_tracks_del

import (
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/domain"
)

// Convert 是纯函数：对齐 playlist_tracks_del.rs:33-45。
// 该端点不返回逐条 outcome，故 outcomes/replaced_file_ids 均为 nil。
func Convert(raw []byte) (*domain.CloudTrackChange, *apierr.ApiError) {
	v, apiErr := cloudlist.Decode[wireData](raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return &domain.CloudTrackChange{
		UserID:           v.UserID,
		CloudListID:      v.ListID,
		ProviderStatus:   v.Status,
		PreviousRevision: v.PreListVer,
		Revision:         v.ListVer,
		SongCount:        v.Count,
		Outcomes:         nil,
		ReplacedFileIDs:  nil,
	}, nil
}
