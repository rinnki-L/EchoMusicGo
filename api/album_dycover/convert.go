package album_dycover

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → *DynamicCover。对齐 album_dycover.rs:47-86。
//
// 规则：data 第一项；无 dycover → nil；album_id 回退 base.album_id → 入参 albumID；
// 只收合法 http(s)（scheme 区分 http/https、host 非空）、去空串、保序去重；
// 合并后为空 → nil。
func Convert(raw []byte, albumID uint64) (*DynamicCover, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status != 1 {
		return nil, apierr.Business(env.ErrorCode)
	}
	items, err := decodeItems(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	if len(items) == 0 {
		return nil, nil
	}
	item := items[0]
	video, _ := optionalObject(item["dycover"])
	if video == nil {
		return nil, nil
	}

	resolved := albumID
	if base, ok := optionalObject(item["base"]); ok && base != nil {
		if value, ok := optionalNumber(base["album_id"]); ok {
			resolved = value
		}
	}

	var urls []string
	seen := map[string]bool{}
	add := func(value *string) {
		if value == nil || *value == "" || !validCoverURL(*value) {
			return
		}
		if seen[*value] {
			return
		}
		seen[*value] = true
		urls = append(urls, *value)
	}
	add(optionalString(video["h264_url"]))
	// h264_backup_url: Option<Vec<String>>，任一元素非字符串 → 整个字段 None。
	if backups, ok := optionalStringList(video["h264_backup_url"]); ok {
		for i := range backups {
			add(&backups[i])
		}
	}
	if len(urls) == 0 {
		return nil, nil
	}
	return &DynamicCover{AlbumID: strconv.FormatUint(resolved, 10), URLs: urls}, nil
}

// decodeItems 对齐 response.rs:79-87 list()：null 或空对象 → 空列表；
// 否则必须是数组，且每个元素必须是对象（Vec<Item> 元素严格）。
func decodeItems(raw json.RawMessage) ([]map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	value, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, nil
	}
	if object, ok := value.(map[string]any); ok && len(object) == 0 {
		return nil, nil
	}
	array, ok := value.([]any)
	if !ok {
		return nil, errors.New("data 不是列表")
	}
	items := make([]map[string]any, 0, len(array))
	for _, entry := range array {
		object, ok := entry.(map[string]any)
		if !ok {
			return nil, errors.New("data 元素不是对象")
		}
		items = append(items, object)
	}
	return items, nil
}

// optionalObject 对齐 response::optional：null → (nil,true)，非对象 → (nil,false)。
func optionalObject(value any) (map[string]any, bool) {
	if value == nil {
		return nil, true
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	return object, true
}

// optionalString 对齐 Option<String>：只接字符串，其余 → nil。
func optionalString(value any) *string {
	if text, ok := value.(string); ok {
		return &text
	}
	return nil
}

// optionalNumber 对齐 Option<u64>：只接 JSON 数字（serde 不把字符串数字
// 解成 u64），读不懂 → 回退调用方入参。
func optionalNumber(value any) (uint64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	return jsonutil.ExactUnsigned(number)
}

// optionalStringList 对齐 Option<Vec<String>>：null → (nil,true)；
// 元素非字符串 → 整个字段 None（false）。
func optionalStringList(value any) ([]string, bool) {
	if value == nil {
		return nil, true
	}
	array, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(array))
	for _, entry := range array {
		text, ok := entry.(string)
		if !ok {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

// validCoverURL 对齐 album_dycover.rs:69-74：可解析、scheme ∈ {http,https}、
// host 存在。返回原串（签名 URL 原样保存在内存里）。
func validCoverURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return false
	}
	return parsed.Host != ""
}
