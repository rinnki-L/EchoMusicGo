package user_listen_report

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// cscWire 对齐 user_listen_report.rs:36-46（status/errcode/error_code/data 全 optional）。
type cscWire struct {
	Status    *uint32         `json:"status"`
	Errcode   *int64          `json:"errcode"`
	ErrorCode *int64          `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// envelope 对齐 user_listen_report.rs:75-87：status==0 或任一错误码非 0 → business。
func envelope(raw []byte) (*cscWire, *apierr.ApiError) {
	var w cscWire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	var code *int64
	if w.ErrorCode != nil && *w.ErrorCode != 0 {
		code = w.ErrorCode
	} else if w.Errcode != nil && *w.Errcode != 0 {
		code = w.Errcode
	}
	if (w.Status != nil && *w.Status == 0) || code != nil {
		var failure *apierr.ApiError
		if code != nil {
			failure = apierr.Business(*code)
		} else {
			failure = apierr.New(apierr.KindBusiness, "音乐服务拒绝了上报")
		}
		failure.Message = "音乐服务拒绝了上报"
		return nil, failure
	}
	return &w, nil
}

// Acceptance 对齐 user_listen_report.rs:63-66。
type Acceptance struct {
	Accepted bool `json:"accepted"`
}

// Convert 对齐 user_listen_report.rs:88-91。
func Convert(raw []byte) (*Acceptance, *apierr.ApiError) {
	if _, err := envelope(raw); err != nil {
		return nil, err
	}
	return &Acceptance{Accepted: true}, nil
}
