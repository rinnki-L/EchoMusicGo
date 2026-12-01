package video_privilege

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 对齐 video_privilege.rs:37-42：decode_envelope + success，data 直接是 Row 列表。
func Convert(raw []byte) ([]Row, error) {
	var env struct {
		Status    uint32            `json:"status"`
		ErrorCode int64             `json:"error_code"`
		Data      []json.RawMessage `json:"data"`
	}
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	rows := make([]Row, 0, len(env.Data))
	for _, rawRow := range env.Data {
		row, err := convertRow(rawRow)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func convertRow(raw []byte) (Row, error) {
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return Row{}, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return Row{}, apierr.Decode()
	}
	var row Row
	if err := jsonutil.FromValue(obj, &row); err != nil {
		return Row{}, apierr.Decode()
	}
	ext := map[string]any{}
	for k, v := range obj {
		switch k {
		case "hash", "name", "singer_name", "id", "privilege", "status", "level", "pay_type", "relate_goods":
			continue
		}
		ext[k] = v
	}
	row.Extension = ext
	return row, nil
}
