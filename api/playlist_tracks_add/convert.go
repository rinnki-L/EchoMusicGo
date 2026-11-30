package playlist_tracks_add

import (
	"encoding/json"

	"probe/api/cloudlist"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 playlist_tracks_add.rs:55-88。
// 嵌套 code 不是第二层错误码：只原样保留，不因固定值门禁失败。
func Convert(raw []byte) (*domain.CloudTrackChange, *apierr.ApiError) {
	v, apiErr := cloudlist.Decode[wireData](raw)
	if apiErr != nil {
		return nil, apiErr
	}
	replaced := replacedFileIDs(v.DelFileIDs)
	outcomes := make([]domain.TrackWriteOutcome, 0, len(v.Info))
	for _, item := range v.Info {
		outcomes = append(outcomes, domain.TrackWriteOutcome{
			Position:     nil,
			FileID:       item.FileID,
			SongID:       item.MixSongID,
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
		// 上游 outcomes 恒为 Some（playlist_tracks_add.rs:85）。
		Outcomes:        &outcomes,
		ReplacedFileIDs: replaced,
	}, nil
}

// replacedFileIDs 对齐 playlist_tracks_add.rs:61-65：只有数组形态才存在，
// 每个元素按 u64 严格解码，坏元素留 nil（逐条 .ok() 语义）。
func replacedFileIDs(raw json.RawMessage) *[]*uint64 {
	if len(raw) == 0 {
		return nil
	}
	parsed, err := jsonutil.Parse(raw)
	if err != nil {
		return nil
	}
	arr, ok := parsed.([]any)
	if !ok {
		return nil
	}
	out := make([]*uint64, 0, len(arr))
	for _, element := range arr {
		var id *uint64
		if number, ok := element.(json.Number); ok {
			if value, ok := jsonutil.ExactUnsigned(number); ok {
				id = &value
			}
		}
		out = append(out, id)
	}
	return &out
}
