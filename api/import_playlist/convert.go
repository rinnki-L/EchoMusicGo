package import_playlist

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// asset 对齐 import_playlist.rs:169-173：Asset 信封用 status/errcode，成功后返回 data 原文。
func asset(raw []byte) (json.RawMessage, *apierr.ApiError) {
	var env jsonutil.ErrcodeEnvelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.Errcode); failure != nil {
		return nil, failure
	}
	return env.Data, nil
}

// asObject 要求 data 是 JSON 对象（上游 from_value::<Struct> 对 Null/非对象报 decode）。
func asObject(raw json.RawMessage) (map[string]any, *apierr.ApiError) {
	if len(raw) == 0 {
		return nil, apierr.Decode()
	}
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	return obj, nil
}

// convertCreated 对齐 import_playlist.rs:174-191：新建链接/截图任务后的确认。
func convertCreated(raw []byte) (*ImportTask, *apierr.ApiError) {
	data, apiErr := asset(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	obj, apiErr := asObject(data)
	if apiErr != nil {
		return nil, apiErr
	}
	var w wireCreated
	if err := jsonutil.FromValue(obj, &w); err != nil {
		return nil, apierr.Decode()
	}
	return &ImportTask{
		TaskID:      w.ID,
		UserID:      w.UserID,
		CloudListID: w.ListID,
		Source:      w.Source,
		TaskType:    w.TaskType,
		Status:      w.Status,
	}, nil
}

// convertStatus 对齐 import_playlist.rs:192-219：任务状态列表；data 为 null → 空列表。
func convertStatus(raw []byte) ([]ImportTask, *apierr.ApiError) {
	data, apiErr := asset(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if len(data) == 0 || string(data) == "null" {
		return []ImportTask{}, nil
	}
	root, err := jsonutil.Parse(data)
	if err != nil {
		return nil, apierr.Decode()
	}
	arr, ok := root.([]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var rows []wireStatus
	if err := jsonutil.FromValue(arr, &rows); err != nil {
		return nil, apierr.Decode()
	}
	out := make([]ImportTask, 0, len(rows))
	for _, r := range rows {
		out = append(out, ImportTask{
			TaskID:      r.ID,
			UserID:      r.UserID,
			CloudListID: r.ListID,
			Source:      r.Source,
			TaskType:    r.TaskType,
			Status:      r.Status,
			Title:       r.Name,
			Total:       r.SongsNum,
			Matched:     r.MatchedNum,
			Imported:    r.ImportedNum,
			Missed:      r.MissedNum,
			Message:     r.Msg,
		})
	}
	return out, nil
}

// convertResult 对齐 import_playlist.rs:220-253：导入明细（Result 信封用 error_code）。
func convertResult(raw []byte, page, size uint32) (*ImportResult, *apierr.ApiError) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	obj, apiErr := asObject(env.Data)
	if apiErr != nil {
		return nil, apiErr
	}
	var w wireResult
	if err := jsonutil.FromValue(obj, &w); err != nil {
		return nil, apierr.Decode()
	}
	missed := make([]MissedTrack, 0, len(w.Missed))
	for _, m := range w.Missed {
		missed = append(missed, MissedTrack{
			Title:  m.AudioName,
			Artist: m.AuthorName,
			Album:  m.AlbumName,
			Reason: m.Reason,
		})
	}
	return &ImportResult{
		Task: ImportTask{
			TaskID:      w.ID,
			UserID:      w.UserID,
			CloudListID: w.ListID,
			Source:      w.Source,
			TaskType:    nil,
			Status:      w.Status,
			Title:       w.Name,
			Total:       w.SongsNum,
			Matched:     nil,
			Imported:    w.ImportedNum,
			Missed:      w.MissedNum,
		},
		MissedTracks: missed,
		Page:         page,
		PageSize:     size,
	}, nil
}

// convertUpload 对齐 import_playlist.rs:254-258：submit_img 只验证成功，固定 uploaded=true。
func convertUpload(raw []byte) (*ImportUpload, *apierr.ApiError) {
	if _, apiErr := asset(raw); apiErr != nil {
		return nil, apiErr
	}
	return &ImportUpload{Uploaded: true}, nil
}

// convertCount 对齐 import_playlist.rs:259-263：任务计数。
func convertCount(raw []byte) (*ImportCount, *apierr.ApiError) {
	data, apiErr := asset(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	obj, apiErr := asObject(data)
	if apiErr != nil {
		return nil, apiErr
	}
	var w wireCount
	if err := jsonutil.FromValue(obj, &w); err != nil {
		return nil, apierr.Decode()
	}
	return &ImportCount{UserID: w.UserID, Count: w.Count, FailedCount: w.FailCount}, nil
}
