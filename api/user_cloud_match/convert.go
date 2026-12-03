package user_cloud_match

import (
	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// convert 对齐 user_cloud_match.rs:46-72：data 为数组时按分组处理，每组是数组
// 则逐行解码 Match，否则作为 extension 原样保留；data 非数组时包成单元素。
func convert(raw []byte) (*Matches, *apierr.ApiError) {
	var w wire
	if err := apiutil.Decode(raw, &w); err != nil {
		return nil, apierr.Coerce(err)
	}
	if w.ErrorCode == 20017 {
		return nil, apierr.Authentication(20017)
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}

	var parsed any
	if len(w.Data) > 0 {
		v, perr := jsonutil.Parse(w.Data)
		if perr != nil {
			return nil, apierr.Decode()
		}
		parsed = v
	}

	var groups []any
	if arr, ok := parsed.([]any); ok {
		groups = arr
	} else {
		groups = []any{parsed}
	}

	result := &Matches{Matches: []Match{}, Extensions: []any{}}
	for _, group := range groups {
		if rows, ok := group.([]any); ok {
			for _, row := range rows {
				match, apiErr := matchFromValue(row)
				if apiErr != nil {
					return nil, apiErr
				}
				result.Matches = append(result.Matches, match)
			}
			continue
		}
		result.Extensions = append(result.Extensions, group)
	}
	return result, nil
}

// matchFromValue 对齐 `from_value::<Match>(row)`；audio_info 的扩展同样从原始
// map 捕获。
func matchFromValue(row any) (Match, *apierr.ApiError) {
	rowMap, ok := row.(map[string]any)
	if !ok {
		return Match{}, apierr.Decode()
	}
	var wr wireMatch
	if err := jsonutil.FromValue(rowMap, &wr); err != nil {
		return Match{}, apierr.Decode()
	}
	var audio *Audio
	if wr.AudioInfo != nil {
		var ext map[string]any
		if audioMap, ok := rowMap["audio_info"].(map[string]any); ok {
			ext = user_cloud.Remaining(audioMap, audioConsumedKeys...)
		}
		audio = &Audio{Hash: wr.AudioInfo.Hash, Extensions: ext}
	}
	return Match{
		AlbumAudioID: wr.AlbumAudioID,
		AudioID:      wr.AudioID,
		AuthorName:   wr.AuthorName,
		Songname:     wr.Songname,
		AudioInfo:    audio,
		Extensions:   user_cloud.Remaining(rowMap, matchConsumedKeys...),
	}, nil
}
