package ai_free_scene

import (
	"sort"

	"probe/api/aifree"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// knownSceneKeys 是与 Scene 显式字段对应的键；其余进 Extensions。
var knownSceneKeys = map[string]bool{
	"scene_id": true, "scene_name": true, "tagid": true, "sort": true,
	"icon_url": true, "home_icon_url": true, "home_icon_dark_url": true,
}

// Convert 是纯函数：原始响应 → 场景列表（按 sort 升序，nil 在前）。对齐 ai_free_scene.rs:54-62。
func Convert(raw []byte) ([]Scene, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.Errcode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	scenes := make([]Scene, 0, len(d.Scenes))
	for _, rawScene := range d.Scenes {
		root, err := aifree.Parse(rawScene)
		if err != nil {
			return nil, apierr.Decode()
		}
		m := aifree.Obj(root)
		scene := Scene{
			ID:              aifree.Text(m["scene_id"]),
			Name:            aifree.Text(m["scene_name"]),
			TagID:           jsonutil.OptionalInt(m["tagid"]),
			Sort:            jsonutil.OptionalInt(m["sort"]),
			IconURL:         aifree.Text(m["icon_url"]),
			HomeIconURL:     aifree.Text(m["home_icon_url"]),
			HomeIconDarkURL: aifree.Text(m["home_icon_dark_url"]),
		}
		for key, value := range m {
			if knownSceneKeys[key] {
				continue
			}
			if scene.Extensions == nil {
				scene.Extensions = map[string]any{}
			}
			scene.Extensions[key] = value
		}
		scenes = append(scenes, scene)
	}
	sort.SliceStable(scenes, func(i, j int) bool {
		a, b := scenes[i].Sort, scenes[j].Sort
		if a == nil {
			return b != nil
		}
		if b == nil {
			return false
		}
		return *a < *b
	})
	return scenes, nil
}
