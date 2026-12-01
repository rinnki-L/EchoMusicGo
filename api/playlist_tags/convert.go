package playlist_tags

import (
	"encoding/json"
	"strconv"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Category 对齐 playlist_tags.rs:44-51 的 Category。端点独有 DTO，按纪律留在
// api/playlist_tags/ 包内，不污染 domain/。position 是 sort 文本解析出的可选值
// （上游 decimal(&sort).ok()）。
type Category struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	ParentID string     `json:"parent_id"`
	Position *uint64    `json:"position"`
	Children []Category `json:"children"`
}

// Convert 是纯函数：原始响应字节 → 分组标签列表。对齐 playlist_tags.rs:52-79。
func Convert(raw []byte) ([]Category, error) {
	// decode_envelope(bytes, "error_code")：status/error_code 严格标量，data 是分组列表。
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	groups, err := decodeGroups(env.Data)
	if err != nil {
		return nil, err
	}

	out := make([]Category, 0, len(groups))
	for _, g := range groups {
		children := make([]Category, 0, len(g.Son))
		for _, t := range g.Son {
			children = append(children, Category{
				ID:       t.TagID,
				Name:     t.TagName,
				ParentID: t.ParentID,
				Position: decimalPosition(t.Sort),
				Children: []Category{},
			})
		}
		out = append(out, Category{
			ID:       g.TagID,
			Name:     g.TagName,
			ParentID: g.ParentID,
			Position: decimalPosition(g.Sort),
			Children: children,
		})
	}
	return out, nil
}

// decodeGroups 对齐上游 data: Vec<Group> 的 list 语义：null / 缺失 / 空对象→空列表；
// 数组→逐项解析（元素严格）；其它形态（字符串/非空对象）→ decode 错误。
func decodeGroups(raw json.RawMessage) ([]wireGroup, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return []wireGroup{}, nil
	}
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	switch v := root.(type) {
	case []any:
		var groups []wireGroup
		if err := jsonutil.FromValue(v, &groups); err != nil {
			return nil, apierr.Decode()
		}
		if groups == nil {
			groups = []wireGroup{}
		}
		return groups, nil
	case map[string]any:
		if len(v) == 0 {
			// response.rs:81-86：空集合也序列化成 {}，归一为空列表。
			return []wireGroup{}, nil
		}
		return nil, apierr.Decode()
	default:
		return nil, apierr.Decode()
	}
}

// decimalPosition 对齐 recommendation_song::decimal：u64 解析失败 → nil（上游 .ok()）。
func decimalPosition(value string) *uint64 {
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}
