package user_cloud_match

import (
	"encoding/json"

	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Match 对齐 user_cloud_match.rs:18-32：一条云盘已有歌曲匹配。
type Match struct {
	AlbumAudioID *uint64        `json:"album_audio_id"`
	AudioID      *uint64        `json:"audio_id"`
	AuthorName   string         `json:"author_name"`
	Songname     string         `json:"songname"`
	AudioInfo    *Audio         `json:"audio_info"`
	Extensions   map[string]any `json:"-"`
}

// Audio 对齐 user_cloud_match.rs:33-39：匹配文件的指纹信息。
type Audio struct {
	Hash       string         `json:"hash"`
	Extensions map[string]any `json:"-"`
}

// Matches 对齐 user_cloud_match.rs:41-45：展开后的匹配列表与未映射组。
type Matches struct {
	Matches    []Match `json:"matches"`
	Extensions []any   `json:"extensions"`
}

// MarshalJSON 对齐上游 #[serde(flatten)]：扩展键与已知字段同层输出。
func (m Match) MarshalJSON() ([]byte, error) {
	out := make(map[string]any, len(m.Extensions)+5)
	out["album_audio_id"] = m.AlbumAudioID
	out["audio_id"] = m.AudioID
	out["author_name"] = m.AuthorName
	out["songname"] = m.Songname
	out["audio_info"] = m.AudioInfo
	for key, value := range m.Extensions {
		if _, exists := out[key]; !exists {
			out[key] = value
		}
	}
	return json.Marshal(out)
}

// MarshalJSON 对齐上游 #[serde(flatten)]：扩展键与 hash 同层输出。
func (a Audio) MarshalJSON() ([]byte, error) {
	out := make(map[string]any, len(a.Extensions)+1)
	out["hash"] = a.Hash
	for key, value := range a.Extensions {
		if _, exists := out[key]; !exists {
			out[key] = value
		}
	}
	return json.Marshal(out)
}

type wireMatch struct {
	AuthorName string `json:"author_name"`
	Songname   string `json:"songname"`
}

type wireAudio struct {
	Hash string `json:"hash"`
}

// Convert 对齐 user_cloud_match.rs:46-72：信封错误码 → 展开嵌套 groups。
// data 为数组时逐组展开；每组为数组时逐行解码，其余（包括未知 hash 返回的
// 单个空对象）原样保留在 extensions。行不是对象时整条解码失败（上游 from_value）。
func Convert(raw []byte) (*Matches, *apierr.ApiError) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := apiutil.Decode(raw, &env); err != nil {
		// apiutil.Decode 的登录过期拦截会返回 *apierr.ApiError（20018）；
		// 只有普通解析失败才归为 decode（对齐 request::decode）。
		return nil, apierr.CoerceDecode(err)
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
	// album_audio_id / audio_id 对齐 response::optional：缺失/null/不可解析/
	// 溢出都转 nil；不能用 *uint64 反射解码（jsonutil 对指针溢出是硬错误）。
	albumAudioID := jsonutil.OptionalUint(obj["album_audio_id"])
	audioID := jsonutil.OptionalUint(obj["audio_id"])
	// audio_info 对齐上游 Option<Audio>（#[serde(default)]，没有 response::optional）：
	// 缺失/null → nil；出现但非 null 非对象（数组/字符串/数字/布尔）→ Decode；
	// 对象内 hash 走 response::text 宽容语义，未知键进 Audio.extensions。
	var audio *Audio
	if raw, present := obj["audio_info"]; present && raw != nil {
		info, ok := raw.(map[string]any)
		if !ok {
			return Match{}, apierr.Decode()
		}
		var wa wireAudio
		if err := jsonutil.FromValue(info, &wa); err != nil {
			return Match{}, apierr.Decode()
		}
		audio = &Audio{Hash: wa.Hash, Extensions: user_cloud.Remaining(info, "hash")}
	}
	return Match{
		AlbumAudioID: albumAudioID,
		AudioID:      audioID,
		AuthorName:   wire.AuthorName,
		Songname:     wire.Songname,
		AudioInfo:    audio,
		Extensions:   user_cloud.Remaining(obj, "album_audio_id", "audio_id", "author_name", "songname", "audio_info"),
	}, nil
}
