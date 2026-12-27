// Package video_privilege 对应上游 crates/echo-api/src/module/video_privilege.rs：
// MV 权限/展示元数据（media.store 网关）。注释明确：这是展示/权利信息，
// 绝不作为最终播放授权（video_privilege.rs:1）。
package video_privilege

import (
	"encoding/json"
)

// Row 对齐 video_privilege.rs:20-40（Deserialize + Serialize）。
// relate_goods 是嵌套同类行的列表；扩展键进 Extension（#[serde(flatten)]）。
type Row struct {
	Hash        string                     `json:"hash"`
	Name        string                     `json:"name"`
	SingerName  string                     `json:"singer_name"`
	ID          *uint64                    `json:"id"`
	Privilege   *uint32                    `json:"privilege"`
	Status      *uint32                    `json:"status"`
	Level       *uint32                    `json:"level"`
	PayType     *uint32                    `json:"pay_type"`
	RelateGoods []Row                      `json:"relate_goods"`
	Extension   map[string]json.RawMessage `json:"extension"`
}
