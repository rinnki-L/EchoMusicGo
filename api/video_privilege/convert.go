package video_privilege

import (
	"errors"

	"probe/api/videokit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

var errNotList = errors.New("jsonutil: 视频权限 data 应为列表")

// Convert 是纯函数：对齐 video_privilege.rs:42-47。
func Convert(raw []byte) ([]Row, error) {
	status, code, data, apiErr := videokit.DecodeEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if failure := apierr.Success(status, code); failure != nil {
		return nil, failure
	}
	rows, err := decodeRows(data)
	if err != nil {
		return nil, apierr.Decode()
	}
	return rows, nil
}

// decodeRows 对齐 response::list::<Row>：null/空对象 → 空；元素必须是对象。
func decodeRows(data any) ([]Row, error) {
	if data == nil {
		return []Row{}, nil
	}
	if m, ok := data.(map[string]any); ok && len(m) == 0 {
		return []Row{}, nil
	}
	arr, ok := data.([]any)
	if !ok {
		return nil, errNotList
	}
	rows := make([]Row, 0, len(arr))
	for _, element := range arr {
		obj, ok := element.(map[string]any)
		if !ok {
			return nil, errNotList
		}
		var row Row
		if err := jsonutil.FromValue(element, &row); err != nil {
			return nil, err
		}
		videokit.FillExtension(obj, &row)
		nested, err := decodeRows(obj["relate_goods"])
		if err != nil {
			return nil, err
		}
		row.RelateGoods = nested
		rows = append(rows, row)
	}
	return rows, nil
}
