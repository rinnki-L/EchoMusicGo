package user_cloud_match

import "encoding/json"

// Audio 对齐 user_cloud_match.rs:33-39：hash + flatten 扩展。
type Audio struct {
	Hash       string         `json:"hash"`
	Extensions map[string]any `json:"-"`
}

// MarshalJSON 把扩展键平铺进 Audio。
func (a Audio) MarshalJSON() ([]byte, error) {
	known := struct {
		Hash string `json:"hash"`
	}{a.Hash}
	base, err := json.Marshal(known)
	if err != nil {
		return nil, err
	}
	if len(a.Extensions) == 0 {
		return base, nil
	}
	return mergeJSON(base, a.Extensions)
}

// Match 对齐 user_cloud_match.rs:18-32：命名字段 + flatten 扩展。
type Match struct {
	AlbumAudioID *uint64        `json:"album_audio_id"`
	AudioID      *uint64        `json:"audio_id"`
	AuthorName   string         `json:"author_name"`
	Songname     string         `json:"songname"`
	AudioInfo    *Audio         `json:"audio_info"`
	Extensions   map[string]any `json:"-"`
}

// MarshalJSON 把扩展键平铺进 Match。
func (m Match) MarshalJSON() ([]byte, error) {
	known := struct {
		AlbumAudioID *uint64 `json:"album_audio_id"`
		AudioID      *uint64 `json:"audio_id"`
		AuthorName   string  `json:"author_name"`
		Songname     string  `json:"songname"`
		AudioInfo    *Audio  `json:"audio_info"`
	}{m.AlbumAudioID, m.AudioID, m.AuthorName, m.Songname, m.AudioInfo}
	base, err := json.Marshal(known)
	if err != nil {
		return nil, err
	}
	if len(m.Extensions) == 0 {
		return base, nil
	}
	return mergeJSON(base, m.Extensions)
}

// Matches 对齐 user_cloud_match.rs:41-45。
type Matches struct {
	Matches    []Match `json:"matches"`
	Extensions []any   `json:"extensions"`
}

func mergeJSON(base []byte, extra map[string]any) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(base, &obj); err != nil {
		return nil, err
	}
	for key, value := range extra {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		obj[key] = encoded
	}
	return json.Marshal(obj)
}
