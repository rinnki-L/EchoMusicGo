package ai_free_scene_recommend

import (
	"encoding/json"

	"probe/domain"
)

type wire struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

type wireData struct {
	List    []json.RawMessage `json:"list"`
	IsEnd   *uint32           `json:"is_end"`
	CurMark *string           `json:"cur_mark"`
}

// SceneSong 对齐 ai_free_scene_recommend.rs:24-30：歌曲 + 算法路径（flatten 到同对象）。
type SceneSong struct {
	Song    domain.DiscoverySong `json:"song"`
	AlgPath *string              `json:"alg_path"`
}

// Songs 对齐 ai_free_scene_recommend.rs:20-24。
type Songs struct {
	Songs   []SceneSong `json:"songs"`
	IsEnd   *uint32     `json:"is_end"`
	CurMark *string     `json:"cur_mark"`
}
