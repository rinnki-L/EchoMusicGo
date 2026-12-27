package user_follow_message

import (
	"encoding/json"
	"sort"

	"probe/api/socialkit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 user_follow_message.rs:60-111。
//   - status 严格必填、errcode 可缺省（默认 0）；
//   - list 为 Vec<Value>：解析失败的记录进 unmapped；uid 缺失/0、msgtype!=201 也进 unmapped；
//   - 记录按 provider「最新在前」倒序后输出「最早在前」。
func Convert(raw []byte) (*History, *apierr.ApiError) {
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	status, ok := socialkit.StrictUint32(obj, "status")
	if !ok || status == nil {
		return nil, apierr.Decode()
	}
	errcodePtr, ok := socialkit.StrictInt64(obj, "errcode")
	if !ok {
		return nil, apierr.Decode()
	}
	var errcode int64
	if errcodePtr != nil {
		errcode = *errcodePtr
	}
	if failure := apierr.Success(*status, errcode); failure != nil {
		return nil, failure
	}
	rawList, listErr := jsonutil.List[any](obj["list"])
	if listErr != nil {
		return nil, apierr.Decode()
	}
	records := make([]Message, 0, len(rawList))
	unmapped := make([]json.RawMessage, 0)
	var tag *string
	for _, element := range rawList {
		row, isObject := element.(map[string]any)
		if !isObject {
			unmapped = append(unmapped, marshalOrNil(element))
			continue
		}
		var rec wireRecord
		if err := jsonutil.FromValue(row, &rec); err != nil {
			unmapped = append(unmapped, marshalOrNil(element))
			continue
		}
		if tag == nil && rec.Tag != "" {
			t := rec.Tag
			tag = &t
		}
		if rec.UID == nil || *rec.UID == 0 {
			unmapped = append(unmapped, marshalOrNil(element))
			continue
		}
		if rec.Message.MsgType == nil || *rec.Message.MsgType != 201 {
			unmapped = append(unmapped, marshalOrNil(element))
			continue
		}
		records = append(records, Message{
			ID:             rec.MsgID,
			SenderID:       *rec.UID,
			SenderNickname: rec.Message.Nickname,
			Text:           rec.Message.Alert,
			SentAtSeconds:  rec.AddTime,
		})
	}
	// provider 最新在前；会话显示最早在前。
	reverse(records)
	isEnd, ok := socialkit.StrictUint32(obj, "is_end")
	if !ok {
		return nil, apierr.Decode()
	}
	return &History{
		Records:         records,
		Tag:             tag,
		UnmappedRecords: unmapped,
		Ended:           socialkit.Boolean(isEnd),
	}, nil
}

// Merge 对齐 user_follow_message.rs:113-129：合并双向 tag 的历史。
//   - tag 取先有的非空；
//   - 记录拼接后按 id 去重（空 id 不过滤），再按 sent_at_seconds 升序；
//   - ended = first.ended.zip(second.ended).map(a&&b)（任一未知 → nil）。
func Merge(first, second *History) *History {
	out := &History{
		Records:         append([]Message{}, first.Records...),
		Tag:             first.Tag,
		UnmappedRecords: append([]json.RawMessage{}, first.UnmappedRecords...),
	}
	if out.Tag == nil {
		out.Tag = second.Tag
	}
	out.Records = append(out.Records, second.Records...)
	seen := make(map[string]struct{})
	deduped := out.Records[:0]
	for _, row := range out.Records {
		if row.ID == "" {
			deduped = append(deduped, row)
			continue
		}
		if _, dup := seen[row.ID]; dup {
			continue
		}
		seen[row.ID] = struct{}{}
		deduped = append(deduped, row)
	}
	out.Records = deduped
	sort.SliceStable(out.Records, func(i, j int) bool {
		return optionU64Less(out.Records[i].SentAtSeconds, out.Records[j].SentAtSeconds)
	})
	out.UnmappedRecords = append(out.UnmappedRecords, second.UnmappedRecords...)
	if first.Ended != nil && second.Ended != nil {
		v := *first.Ended && *second.Ended
		out.Ended = &v
	}
	return out
}

// optionU64Less 对齐 Rust Option<u64> 的 Ord：None < Some。
func optionU64Less(a, b *uint64) bool {
	if a == nil {
		return b != nil
	}
	if b == nil {
		return false
	}
	return *a < *b
}

func reverse(records []Message) {
	for i, j := 0, len(records)-1; i < j; i, j = i+1, j-1 {
		records[i], records[j] = records[j], records[i]
	}
}

func marshalOrNil(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}
