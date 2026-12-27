package user_cloud_match

import (
	"encoding/json"

	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Match 对齐 user_cloud_match.rs:12-27：一条云盘已有歌曲匹配。
type Match struct {
	AlbumAudioID *uint64
	AudioID      *uint64
	AuthorName   string
	Songname     string
	AudioInfo    *Audio
	Extensions   map[string]any
}

// Audio 对齐 user_cloud_match.rs:28-36：匹配文件的指纹信息。
type Audio struct {
	Hash       string
	Extensions map[string]any
}

// Matches 对齐 user_cloud_match.rs:39-43：展开后的匹配列表与未映射组。
type Matches struct {
	Matches    []Match
	Extensions []any
}

type wireMatch struct {
	AlbumAudioID *uint64 `json:"album_audio_id"`
	AudioID      *uint64 `json:"audio_id"`
	AuthorName   string  `json:"author_name"`
	Songname     string  `json:"songname"`
}

type wireAudio struct {
	Hash string `json:"hash"`
}

// Convert 对齐 user_cloud_match.rs:44-69：信封错误码 → 展开嵌套 groups。
// data 为数组时逐组展开；每组为数组时逐行解码，其余（包括未知 hash 返回的
// 单个空对象）原样保留在 extensions。行不是对象时整条解码失败（上游 from_value）。
func Convert(raw []byte) (*Matches, *apierr.ApiError) {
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

	var data any
	if len(env.Data) > 0 {
		parsed, err := jsonutil.Parse(env.Data)
		if err != nil {
			return nil, apierr.Decode()
		}
		data = parsed
	}

	groups, ok := data.([]any)
	if !ok {
		// 缺失/null/单对象都按一个组处理，对齐上游 `other => vec![other]`。
		groups = []any{data}
	}

	out := &Matches{Matches: []Match{}, Extensions: []any{}}
	for _, group := range groups {
		rows, ok := group.([]any)
		if !ok {
			out.Extensions = append(out.Extensions, group)
			continue
		}
		for _, row := range rows {
			obj, ok := row.(map[string]any)
			if !ok {
				return nil, apierr.Decode()
			}
			match, apiErr := convertMatch(obj)
			if apiErr != nil {
				return nil, apiErr
			}
			out.Matches = append(out.Matches, match)
		}
	}
	return out, nil
}

func convertMatch(obj map[string]any) (Match, *apierr.ApiError) {
	var wire wireMatch
	if err := jsonutil.FromValue(obj, &wire); err != nil {
		return Match{}, apierr.Decode()
	}
	// audio_info 对应 Option<Audio>：非对象（含 null）→ nil；对象内 hash 走
	// response::text 宽容语义，未知键进 Audio.extensions。
	var audio *Audio
	if info, ok := obj["audio_info"].(map[string]any); ok {
		var wa wireAudio
		if err := jsonutil.FromValue(info, &wa); err != nil {
			return Match{}, apierr.Decode()
		}
		audio = &Audio{Hash: wa.Hash, Extensions: user_cloud.Remaining(info, "hash")}
	}
	return Match{
		AlbumAudioID: wire.AlbumAudioID,
		AudioID:      wire.AudioID,
		AuthorName:   wire.AuthorName,
		Songname:     wire.Songname,
		AudioInfo:    audio,
		Extensions:   user_cloud.Remaining(obj, "album_audio_id", "audio_id", "author_name", "songname", "audio_info"),
	}, nil
}
