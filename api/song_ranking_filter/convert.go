package song_ranking_filter

// 解码逐行对齐 module/song_ranking_filter.rs 的 convert。

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain/jsonutil"
)

var rankingKeys = []string{"list"}

var achievementKeys = []string{
	"area", "count", "platform", "top_ranking",
	"logo_pic", "name", "platform_name", "share_pic",
}

// Convert 是纯函数：原始响应 → 上榜详情 Ranking。对齐 convert(bytes)：
// request::decode → success(status, errcode.unwrap_or_default()) → data（object 语义）。
func Convert(raw []byte) (*Ranking, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	code := int64(0)
	if w.Errcode != nil {
		code = *w.Errcode
	}
	if failure := apierr.Success(w.Status, code); failure != nil {
		return nil, failure
	}
	return convertRanking(w.Data), nil
}

// convertRanking 对齐 object::<Ranking>：data 非对象或无法解码 → 零值 Ranking
// （空 list、无 extension）。
func convertRanking(raw json.RawMessage) *Ranking {
	empty := &Ranking{List: make([]Achievement, 0)}
	if len(raw) == 0 {
		return empty
	}
	ir, err := jsonutil.Parse(raw)
	if err != nil {
		return empty
	}
	obj, ok := ir.(map[string]any)
	if !ok {
		return empty
	}
	var wr wireRanking
	if err := jsonutil.FromValue(obj, &wr); err != nil {
		return empty
	}
	var listArr []any
	if v, ok := obj["list"].([]any); ok {
		listArr = v
	}
	out := &Ranking{List: make([]Achievement, 0, len(wr.List))}
	for i, wa := range wr.List {
		var itemMap map[string]any
		if i < len(listArr) {
			itemMap, _ = listArr[i].(map[string]any)
		}
		out.List = append(out.List, achievementToDTO(wa, extensionOf(itemMap, achievementKeys)))
	}
	out.ProviderExtension = extensionOf(obj, rankingKeys)
	return out
}

func achievementToDTO(w wireAchievement, ext map[string]json.RawMessage) Achievement {
	return Achievement{
		Area:              w.Area,
		Count:             w.Count,
		Platform:          w.Platform,
		TopRanking:        w.TopRanking,
		LogoPic:           w.LogoPic,
		Name:              w.Name,
		PlatformName:      w.PlatformName,
		SharePic:          w.SharePic,
		ProviderExtension: ext,
	}
}

// extensionOf 收集 m 中不在 known 的键为原始 JSON；空则 nil。
func extensionOf(m map[string]any, known []string) map[string]json.RawMessage {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]json.RawMessage)
	for key, val := range m {
		if contains(known, key) {
			continue
		}
		if b, err := json.Marshal(val); err == nil {
			out[key] = b
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func contains(list []string, needle string) bool {
	for _, item := range list {
		if item == needle {
			return true
		}
	}
	return false
}
