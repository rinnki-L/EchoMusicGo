package login_device

import (
	"encoding/json"
	"errors"
	"sort"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

// codeLoginExpired 对齐 login_device.rs:43-45 的显式分支（与 request::decode
// 的全局拦截同码）。
const codeLoginExpired int64 = 20018

var errNotList = errors.New("jsonutil: 无法解码接口响应字段（应为列表）")

// Convert 是纯函数：对齐 login_device.rs:41-86。
// 判定顺序：20018 认证 → 业务成功 → data 必须是对象 → li 逐行 → 排序。
func Convert(raw []byte, currentMID string) ([]domain.LoginDevice, *apierr.ApiError) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, asDecodeError(err)
	}
	if env.ErrorCode == codeLoginExpired {
		return nil, apierr.Authentication(codeLoginExpired)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	// 上游 from_value::<Data>(w.data)：data 缺失/null/非对象都是 decode 错误。
	if len(env.Data) == 0 {
		return nil, apierr.Decode()
	}
	parsed, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	if _, ok := parsed.(map[string]any); !ok {
		return nil, apierr.Decode()
	}
	var data wireData
	if err := jsonutil.FromValue(parsed, &data); err != nil {
		return nil, apierr.Decode()
	}
	rows, err := decodeRows(data.LI)
	if err != nil {
		return nil, apierr.Decode()
	}

	devices := make([]domain.LoginDevice, 0, len(rows))
	for _, row := range rows {
		devices = append(devices, domain.LoginDevice{
			ID:                   row.MID,
			TransportFingerprint: row.MT,
			Model:                row.Dev,
			Platform:             row.App,
			Location:             row.Loc,
			LoginType:            row.LoginType,
			ActiveAtSeconds:      row.T,
			NewAtSeconds:         row.New,
			AppID:                row.AppID,
			ClientVersion:        row.Ver,
			Current:              row.MID == currentMID,
		})
	}
	// 对齐 login_device.rs:73-78：当前设备优先，其次按最近活跃时间降序
	// （Option 的 None 排在末尾）。稳定排序保留同值行的原始顺序。
	sort.SliceStable(devices, func(i, j int) bool {
		if devices[i].Current != devices[j].Current {
			return devices[i].Current
		}
		return activeAfter(devices[i].ActiveAtSeconds, devices[j].ActiveAtSeconds)
	})
	return devices, nil
}

// decodeRows 对齐 response::list::<Row>：null/{} → 空；元素必须是对象，
// 元素内的文本字段按 text 宽容、可选数值按 optional（越界仍报错）。
func decodeRows(src any) ([]wireRow, error) {
	if src == nil {
		return []wireRow{}, nil
	}
	if object, ok := src.(map[string]any); ok && len(object) == 0 {
		return []wireRow{}, nil
	}
	array, ok := src.([]any)
	if !ok {
		return nil, errNotList
	}
	rows := make([]wireRow, len(array))
	for i, element := range array {
		if _, ok := element.(map[string]any); !ok {
			return nil, errNotList
		}
		if err := jsonutil.FromValue(element, &rows[i]); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

// activeAfter 报告 a 是否应排在 b 之前（降序，nil 最小）。
func activeAfter(a, b *uint64) bool {
	switch {
	case a == nil:
		return false
	case b == nil:
		return true
	default:
		return *a > *b
	}
}

// asDecodeError 保留 ApiError（含 20018 登录过期），其余按解码失败处理。
func asDecodeError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.Decode()
}
