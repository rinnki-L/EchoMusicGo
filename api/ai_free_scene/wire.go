// Package ai_free_scene 实现概念免费听的场景配置端点（上游 module/ai_free_scene.rs）：
// 场景标签与展示顺序来自服务端配置，不硬编码目录。
package ai_free_scene

import "encoding/json"

type wire struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

type wireData struct {
	Scenes []json.RawMessage `json:"scenes"`
}

// Scene 对齐 ai_free_scene.rs:30-52：已知字段 + 其余 provider 扩展（flatten）。
type Scene struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	TagID           *int64         `json:"tag_id"`
	Sort            *int64         `json:"sort"`
	IconURL         string         `json:"icon_url"`
	HomeIconURL     string         `json:"home_icon_url"`
	HomeIconDarkURL string         `json:"home_icon_dark_url"`
	Extensions      map[string]any `json:"extensions,omitempty"`
}
