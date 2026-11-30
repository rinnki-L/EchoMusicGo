package playlist_tracks_sort

import (
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/domain"
)

// Convert 是纯函数：对齐 playlist_tracks_sort.rs:52-74。
// 返回对与请求顺序独立，position 取响应 sort。
func Convert(raw []byte) (*domain.CloudTrackChange, *apierr.ApiError) {
	v, apiErr := cloudlist.Decode[wireData](raw)
	if apiErr != nil {
		return nil, apiErr
	}
	outcomes := make([]domain.TrackWriteOutcome, 0, len(v.Info))
	for _, item := range v.Info {
		outcomes = append(outcomes, domain.TrackWriteOutcome{
			Position:     item.Sort,
			FileID:       item.FileID,
			SongID:       nil,
			ResourceCode: item.Code,
		})
	}
	return &domain.CloudTrackChange{
		UserID:           v.UserID,
		CloudListID:      v.ListID,
		ProviderStatus:   v.Status,
		PreviousRevision: v.PreListVer,
		Revision:         v.ListVer,
		SongCount:        v.Count,
		// 上游 outcomes 恒为 Some（playlist_tracks_sort.rs:72）。
		Outcomes:        &outcomes,
		ReplacedFileIDs: nil,
	}, nil
}
