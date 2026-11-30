package user_cloud_upload

import (
	"encoding/json"

	"probe/api/apivalidate"
	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// ValidateHash 对齐 user_cloud_upload.rs:126-131：32 位 ASCII hex，否则
// 「无效的音频指纹」。被 user_cloud_match 复用（match.rs:79）。
func ValidateHash(hash string) *apierr.ApiError {
	if !apivalidate.Hash32(hash) {
		return apierr.New(apierr.KindInput, "无效的音频指纹")
	}
	return nil
}

// convertBSS 对齐 user_cloud_upload.rs:89-96。
func convertBSS(raw []byte) (*BssData, *apierr.ApiError) {
	var w wire
	if err := apiutil.Decode(raw, &w); err != nil {
		return nil, asAPIError(err)
	}
	if w.ErrorCode == 20017 {
		return nil, apierr.Authentication(20017)
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	parsed, perr := jsonutil.Parse(w.Data)
	if perr != nil {
		return nil, apierr.Decode()
	}
	dataObj, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var d BssData
	if err := jsonutil.FromValue(dataObj, &d); err != nil {
		return nil, apierr.Decode()
	}
	return &d, nil
}

// convertAdd 对齐 user_cloud_upload.rs:115-125：data 缺失/null → 空确认。
func convertAdd(raw []byte) (*AddData, *apierr.ApiError) {
	var w wire
	if err := apiutil.Decode(raw, &w); err != nil {
		return nil, asAPIError(err)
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
	if parsed == nil {
		return &AddData{List: []AddedFile{}}, nil
	}
	dataObj, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}

	var counters user_cloud.CloudCounters
	if err := jsonutil.FromValue(dataObj, &counters); err != nil {
		return nil, apierr.Decode()
	}
	var container struct {
		List []json.RawMessage `json:"list"`
	}
	if err := jsonutil.FromValue(dataObj, &container); err != nil {
		return nil, apierr.Decode()
	}
	items := make([]AddedFile, 0, len(container.List))
	for _, rawRow := range container.List {
		rowParsed, rerr := jsonutil.Parse(rawRow)
		if rerr != nil {
			return nil, apierr.Decode()
		}
		rowMap, ok := rowParsed.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		var wr wireAddedFile
		if err := jsonutil.FromValue(rowMap, &wr); err != nil {
			return nil, apierr.Decode()
		}
		items = append(items, AddedFile{
			KVid:         wr.KVid,
			AlbumAudioID: wr.AlbumAudioID,
			Hash:         wr.Hash,
			Metadata:     user_cloud.Remaining(rowMap, addedFileConsumedKeys...),
		})
	}
	return &AddData{CloudCounters: counters, List: items}, nil
}

func asAPIError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
