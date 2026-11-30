package user_history

import (
	"encoding/json"
	"errors"
	"math"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// codeAuthError 对齐 user_history.rs:146-148：20017 单列为认证失败。
const codeAuthError int64 = 20017

// Convert 是纯函数：对齐 user_history.rs:144-159。
// 先判业务失败再解码 data：成功响应里的坏 data 仍是 decode 错误。
func Convert(raw []byte) (*HistoryPage, *apierr.ApiError) {
	// Envelope[json.RawMessage] 对 status/error_code 严格（缺键/null 都失败），
	// data 保持原始字节，先判业务失败再解码。
	var env jsonutil.Envelope[json.RawMessage]
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status != 1 && env.ErrorCode == codeAuthError {
		return nil, apierr.Authentication(codeAuthError)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	parsed, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	// 上游 from_value::<Data> 对根类型严格：null/数组/标量都是 decode 错误。
	if _, ok := parsed.(map[string]any); !ok {
		return nil, apierr.Decode()
	}
	var data wireData
	if err := jsonutil.FromValue(parsed, &data); err != nil {
		return nil, apierr.Decode()
	}
	// songs: response::list —— null/{} → 空，非数组或坏元素 → 错误。
	rows, err := decodeRows(data.Songs)
	if err != nil {
		return nil, apierr.Decode()
	}
	items := make([]HistoryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, convertItem(row))
	}
	page := &HistoryPage{
		UserID:  data.UserID,
		Cursor:  data.BP,
		HasMore: data.HasMore,
		Items:   items,
	}
	// 完成态只跟 has_more；bp_finished 是另一个游标形态，不是标志位。
	if data.HasMore != nil {
		finished := !*data.HasMore
		page.Finished = &finished
	}
	return page, nil
}

// errNotList 只用于内部判定，不进入 ApiError 文本。
var errNotList = errors.New("jsonutil: 无法解码接口响应字段（应为列表）")

// decodeRows 对齐 response::list::<Row>：null/{} → 空；数组元素严格解码。
// jsonutil.List 会把 null 元素落成零值结构体，而上游 Vec<Row> 对 null 报错，
// 这里补上元素形态检查（不改 domain/jsonutil）。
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

func convertItem(row wireRow) HistoryItem {
	info := wireSongInfo{}
	if row.Info != nil {
		info = *row.Info
	}
	songID := row.Mxid
	if songID == "" {
		songID = info.Mixsongid
	}
	album := ""
	if info.Albuminfo != nil {
		album = info.Albuminfo.Name
	}
	return HistoryItem{
		SongID:       songID,
		Name:         info.Name,
		Artist:       info.Singername,
		Album:        album,
		AlbumID:      info.AlbumID,
		AudioID:      info.AudioID,
		Hash:         info.Hash,
		Cover:        info.Cover,
		DurationMS:   info.Timelen,
		Bitrate:      toU32(info.Bitrate),
		PlayCount:    row.Pc,
		LastPlayedAt: row.Ot,
	}
}

// toU32 对齐 `u32::try_from(value).ok()`：越界 → nil，不截断。
func toU32(value *uint64) *uint32 {
	if value == nil || *value > math.MaxUint32 {
		return nil
	}
	out := uint32(*value)
	return &out
}
