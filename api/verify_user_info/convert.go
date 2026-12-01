package verify_user_info

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 verify_user_info.rs:47-64。
//
// 语义（逐项对齐上游）：
//   - status 必填，数字或字符串二选一；error_code → err_code → errcode 取第一个
//     存在的键（存在但不可解析即解码失败，不回退到下一个），全缺省按 0；
//   - status==1 且 code==0 才算确认；否则 business(code)；
//   - data.msg 不参与判定（上游明确它不是接受条件）。
func Convert(raw []byte) (*Acknowledgement, *apierr.ApiError) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	status, ok := wireInteger(w.Status)
	if !ok {
		return nil, apierr.Decode()
	}
	code := int64(0)
	for _, candidate := range []any{w.ErrorCode, w.ErrCode, w.Errcode} {
		if candidate == nil {
			// serde 的 strict_optional 把缺失与 null 都折算成 None。
			continue
		}
		parsed, ok := wireInteger(candidate)
		if !ok {
			return nil, apierr.Decode()
		}
		code = parsed
		break
	}
	if status != 1 || code != 0 {
		return nil, apierr.Business(code)
	}
	return &Acknowledgement{Acknowledged: true}, nil
}
