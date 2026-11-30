package discoverycards

import (
	"encoding/json"
	"strings"

	"probe/api/ai_recommend_song"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Data 对齐 discovery_cards.rs:154-164：解码信封并按 status/error_code
// （缺失时 errcode）判定业务成功，返回 data（缺失 → nil）。
func Data(raw []byte) (any, error) {
	parsed, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	status := uint32(0)
	code := int64(0)
	if object, ok := parsed.(map[string]any); ok {
		if value, ok := asU64(object["status"]); ok {
			status = uint32(value)
		}
		if value, ok := asI64(object["error_code"]); ok {
			code = value
		} else if value, ok := asI64(object["errcode"]); ok {
			code = value
		}
	}
	if failure := apierr.Success(status, code); failure != nil {
		return nil, failure
	}
	if object, ok := parsed.(map[string]any); ok {
		if value, present := object["data"]; present {
			return value, nil
		}
	}
	return nil, nil
}

// Convert 是纯函数：对齐 discovery_cards.rs:178-271 的卡片转换。
func Convert(id uint32, raw []byte) (*Card, error) {
	d, err := Data(raw)
	if err != nil {
		return nil, err
	}
	info := asMap(get(d, "card_info"))
	title, _ := asString(get(info, "card_title"))
	description := cardDescription(id, info, d)

	rows, _ := asArray(get(d, "song_list"))
	if rows == nil {
		rows = []any{}
	}

	type groupSpec struct {
		raw   map[string]any
		start int
		count int
	}
	specs := make([]groupSpec, 0)
	if id == tagCardID {
		if tags, ok := asArray(get(d, "tag_list")); ok {
			for _, tag := range tags {
				tagObject, ok := tag.(map[string]any)
				if !ok {
					continue
				}
				list, ok := asArray(get(tagObject, "song_list"))
				if !ok {
					continue
				}
				specs = append(specs, groupSpec{raw: tagObject, start: len(rows), count: len(list)})
				rows = append(rows, list...)
			}
		}
	}
	if id == aiRecommendCard {
		rows, _ = asArray(get(d, "list"))
		if rows == nil {
			rows = []any{}
		}
	}

	songs := make([]domain.DiscoverySong, 0, len(rows))
	for _, row := range rows {
		song, err := ai_recommend_song.ConvertSong(row)
		if err != nil {
			return nil, err
		}
		songs = append(songs, song)
	}

	if id == 3102 {
		if _, ok := asString(get(info, "label_name")); ok {
			specs = append(specs, groupSpec{raw: info, start: 0, count: len(songs)})
		}
	}
	groups := make([]Group, 0, len(specs))
	for _, spec := range specs {
		groups = append(groups, buildGroup(spec.raw, songs, spec.start, spec.count))
	}

	var count *uint64
	if value, ok := asU64(get(d, "song_count")); ok {
		count = &value
	}
	return &Card{
		ID:                id,
		Title:             title,
		Description:       description,
		Songs:             songs,
		Items:             []any{},
		Groups:            groups,
		Count:             count,
		ProviderExtension: cardProviderExtension(d, id),
	}, nil
}

// cardDescription 对齐 discovery_cards.rs:181-208。
func cardDescription(id uint32, info any, d any) string {
	for _, key := range []string{"song_name", "label_desc"} {
		if text, ok := asString(get(info, key)); ok && strings.TrimSpace(text) != "" {
			return text
		}
	}
	switch id {
	case 3101:
		parts := make([]string, 0, 2)
		for _, key := range []string{"start_day", "end_day"} {
			if text, ok := asString(get(info, key)); ok && strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, " — ")
	case tagCardID:
		tags, _ := asArray(get(d, "tag_list"))
		labels := make([]string, 0, 3)
		for index, tag := range tags {
			if index >= 3 {
				break
			}
			if text, ok := asString(get(tag, "label_name")); ok && strings.TrimSpace(text) != "" {
				labels = append(labels, text)
			}
		}
		return strings.Join(labels, " · ")
	default:
		return ""
	}
}

// buildGroup 对齐 discovery_cards.rs:231-249。
func buildGroup(raw map[string]any, songs []domain.DiscoverySong, start, count int) Group {
	preview := make([]Preview, 0)
	for i := 0; i < count && i < 3; i++ {
		index := start + i
		if index >= len(songs) {
			break
		}
		song := songs[index]
		names := make([]string, 0, len(song.Artists))
		for _, artist := range song.Artists {
			names = append(names, artist.Name)
		}
		preview = append(preview, Preview{ID: song.ID, Title: song.Title, Artist: strings.Join(names, " / ")})
	}

	local := make(map[string]any, len(raw))
	for key, value := range raw {
		local[key] = value
	}
	delete(local, "song_list")

	cover := ""
	if text, ok := asString(local["top_cover_pic"]); ok && text != "" {
		cover = text
	} else if text, ok := asString(local["cover_pic"]); ok {
		cover = text
	}
	cover = strings.ReplaceAll(cover, "{size}", "240")

	title, _ := asString(local["label_name"])
	description, _ := asString(local["label_desc"])
	color, _ := asString(local["label_color"])
	return Group{
		ID:                marshalValue(local["label_id"]),
		Title:             title,
		Description:       description,
		CoverURL:          cover,
		Color:             color,
		StartIndex:        start,
		SongCount:         count,
		Preview:           preview,
		ProviderExtension: marshalValue(local),
	}
}

// cardProviderExtension 对齐 discovery_cards.rs:250-260：消费掉已映射的
// 顶层键，其余 provider 事实原样保留（非对象则整体保留）。
func cardProviderExtension(d any, id uint32) json.RawMessage {
	object, ok := d.(map[string]any)
	if !ok {
		return marshalValue(d)
	}
	local := make(map[string]any, len(object))
	for key, value := range object {
		local[key] = value
	}
	delete(local, "song_list")
	if id == aiRecommendCard {
		delete(local, "list")
	}
	if id == tagCardID {
		delete(local, "tag_list")
	}
	return marshalValue(local)
}

func marshalValue(value any) json.RawMessage {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return encoded
}

func get(value any, key string) any {
	if object, ok := value.(map[string]any); ok {
		return object[key]
	}
	return nil
}

func asMap(value any) map[string]any {
	object, _ := value.(map[string]any)
	return object
}

func asArray(value any) ([]any, bool) {
	array, ok := value.([]any)
	return array, ok
}

func asString(value any) (string, bool) {
	text, ok := value.(string)
	return text, ok
}

func asU64(value any) (uint64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	return jsonutil.ExactUnsigned(number)
}

func asI64(value any) (int64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	return jsonutil.Signed(number)
}

func cloneObject(value any) any {
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}
	local := make(map[string]any, len(object))
	for key, item := range object {
		local[key] = item
	}
	return local
}

func setKey(value any, key string, item any) {
	if object, ok := value.(map[string]any); ok {
		object[key] = item
	}
}
