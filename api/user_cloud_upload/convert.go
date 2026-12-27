package user_cloud_upload

import (
	"encoding/json"

	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// BssData 对齐 user_cloud_upload.rs:52-72。
type BssData struct {
	Authorization string  `json:"authorization"`
	UploadID      string  `json:"upload_id"`
	ExternalHost  string  `json:"external_host"`
	Hash          string  `json:"hash"`
	Filename      string  `json:"filename"`
	Partnumber    *uint32 `json:"partnumber"`
	TotalLength   *uint64 `json:"total_length"`
}

// decodeEnvelope 解信封并判业务/认证失败，返回 data 原始字节。
func decodeEnvelope(raw []byte) (json.RawMessage, *apierr.ApiError) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.ErrorCode == 20017 {
		return nil, apierr.Authentication(20017)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	return env.Data, nil
}

// ConvertBss 对齐 user_cloud_upload.rs:74-83。
func ConvertBss(raw []byte) (*BssData, *apierr.ApiError) {
	data, apiErr := decodeEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if len(data) == 0 || string(data) == "null" {
		return &BssData{}, nil
	}
	parsed, err := jsonutil.Parse(data)
	if err != nil {
		return nil, apierr.Decode()
	}
	m, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	return &BssData{
		Authorization: textOf(m["authorization"]),
		UploadID:      textOf(m["upload_id"]),
		ExternalHost:  textOf(m["external_host"]),
		Hash:          textOf(m["x-bss-hash"]),
		Filename:      textOf(m["x-bss-filename"]),
		Partnumber:    toU32(numberOf(m["partnumber"])),
		TotalLength:   numberOf(m["total_length"]),
	}, nil
}

// AddData 对齐 user_cloud_upload.rs:85-98（list + flatten counters）。
type AddData struct {
	List     []AddedFile
	Counters user_cloud.CloudCounters
}

// AddedFile 对齐 user_cloud_upload.rs:95-105。
type AddedFile struct {
	KVid         *uint64
	AlbumAudioID *uint64
	Hash         string
	Metadata     map[string]any
}

// ConvertAdd 对齐 user_cloud_upload.rs:106-118。
func ConvertAdd(raw []byte) (*AddData, *apierr.ApiError) {
	data, apiErr := decodeEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if len(data) == 0 || string(data) == "null" {
		return &AddData{}, nil
	}
	parsed, err := jsonutil.Parse(data)
	if err != nil {
		return nil, apierr.Decode()
	}
	m, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	out := &AddData{}
	if rows, ok := m["list"].([]any); ok {
		for _, element := range rows {
			obj, ok := element.(map[string]any)
			if !ok {
				return nil, apierr.Decode()
			}
			out.List = append(out.List, AddedFile{
				KVid:         numberOf(obj["kv_id"]),
				AlbumAudioID: numberOf(obj["album_audio_id"]),
				Hash:         textOf(obj["hash"]),
				Metadata:     remaining(obj, "kv_id", "album_audio_id", "hash"),
			})
		}
	}
	_ = jsonutil.FromValue(m, &out.Counters)
	return out, nil
}

// textOf 对齐 response::text（数字按精确无符号渲染，其它回落空串）。
func textOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		if u, ok := jsonutil.Unsigned(t); ok {
			return uintToStr(u)
		}
		return t.String()
	default:
		if u, ok := jsonutil.Unsigned(v); ok {
			return uintToStr(u)
		}
		return ""
	}
}

func numberOf(v any) *uint64 {
	if u, ok := jsonutil.Unsigned(v); ok {
		return &u
	}
	return nil
}

func toU32(v *uint64) *uint32 {
	if v == nil || *v > 1<<32-1 {
		return nil
	}
	out := uint32(*v)
	return &out
}

func remaining(obj map[string]any, consumed ...string) map[string]any {
	if obj == nil {
		return nil
	}
	skip := make(map[string]struct{}, len(consumed))
	for _, k := range consumed {
		skip[k] = struct{}{}
	}
	out := make(map[string]any, len(obj))
	for k, v := range obj {
		if _, drop := skip[k]; drop {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func uintToStr(u uint64) string {
	if u == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for u > 0 {
		i--
		buf[i] = byte('0' + u%10)
		u /= 10
	}
	return string(buf[i:])
}
