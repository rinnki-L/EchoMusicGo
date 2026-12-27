package blacklist_list

import (
	"encoding/json"
	"math"

	"probe/api/socialkit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 blacklist_list.rs:86-166。
// 保留不完整/未知行、可空元数据与原始 provider 记录；分页元数据坏值只置 nil，
// 不丢弃整页。
func Convert(raw []byte, label Label) (*BlacklistPage, *apierr.ApiError) {
	obj, apiErr := socialkit.ParseEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	// provider_fields：data 对象去掉 items 的全部键。
	provider := make(map[string]json.RawMessage, len(obj))
	for k, v := range obj {
		if k == "items" {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, apierr.Decode()
		}
		provider[k] = b
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	keyName, valueName := "song_k", "song_v"
	if label == LabelSinger {
		keyName, valueName = "singer_k", "singer_v"
	}
	items, err := jsonutil.List[any](d.Items)
	if err != nil {
		return nil, apierr.Decode()
	}
	entries := make([]Entry, 0, len(items))
	for _, element := range items {
		e := Entry{}
		if row, ok := element.(map[string]any); ok {
			e.Key = textPtr(row[keyName])
			if metadata := rowMetadata(row[valueName]); metadata != nil {
				e.Name = textPtr(metadata["n"])
				e.MixSongID = textPtr(metadata["m"])
				e.CreatedAt = textPtr(metadata["t"])
			}
		}
		b, err := json.Marshal(element)
		if err != nil {
			return nil, apierr.Decode()
		}
		e.SourceRecord = b
		entries = append(entries, e)
	}
	return &BlacklistPage{
		ResponseLabel:  rawOrNil(d.ResponseLabel),
		Source:         rawOrNil(d.Source),
		ProviderFields: provider,
		Label:          label,
		Page:           u32OrNil(d.Page),
		PageSize:       u32OrNil(d.PageSize),
		Total:          unsigned(d.Total),
		Items:          entries,
	}, nil
}

// rowMetadata 对齐 blacklist_list.rs:139-143：metadata 是 JSON 字符串就先解析，
// 已是对象直接用，否则 nil。
func rowMetadata(v any) map[string]any {
	switch t := v.(type) {
	case string:
		parsed, err := jsonutil.Parse([]byte(t))
		if err != nil {
			return nil
		}
		if m, ok := parsed.(map[string]any); ok {
			return m
		}
	case map[string]any:
		return t
	}
	return nil
}

// textPtr 对齐 blacklist_list.rs:84-91 的 text：字符串或数字 → 指针，其余 nil。
func textPtr(v any) *string {
	if s, ok := jsonutil.Text(v); ok {
		return &s
	}
	return nil
}

// unsigned 对齐 blacklist_list.rs:93-98：数字或数字字符串 → u64，其余 nil。
func unsigned(v any) *uint64 {
	if v == nil {
		return nil
	}
	if u, ok := jsonutil.Unsigned(v); ok {
		return &u
	}
	return nil
}

func u32OrNil(v any) *uint32 {
	u := unsigned(v)
	if u == nil || *u > math.MaxUint32 {
		return nil
	}
	out := uint32(*u)
	return &out
}

// rawOrNil 把 IR 值序列化为 RawMessage；nil → nil。
func rawOrNil(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}
