package user_cloud_del

import (
	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// convert 对齐 user_cloud_del.rs:43-54：20017 认证 → success → data 为扁平计数。
func convert(raw []byte) (*CloudDeleteResult, *apierr.ApiError) {
	var w wire
	if err := apiutil.Decode(raw, &w); err != nil {
		return nil, apierr.Coerce(err)
	}
	if w.Status != 1 && w.ErrorCode == 20017 {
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
	var counters user_cloud.CloudCounters
	if err := jsonutil.FromValue(dataObj, &counters); err != nil {
		return nil, apierr.Decode()
	}
	return &CloudDeleteResult{Counters: counters}, nil
}
