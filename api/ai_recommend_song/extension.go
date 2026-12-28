package ai_recommend_song

import (
	"encoding/json"

	"probe/api/catalog"
	"probe/domain/jsonutil"
)

// 对齐 crates/echo-api/src/module/ai_recommend_song.rs:234-334：
// provider_extension 只保留未映射的 provider 事实，已消费的键按嵌套路径删除，
// 空对象返回 nil（序列化为 null）。

var songConsumedKeys = []string{
	"mixsongid",
	"album_audio_id",
	"audio_id",
	"songname",
	"author_name",
	"filename",
	"ori_audio_name",
	"official_songname",
	"suffix_audio_name",
	"rec_info",
	"nick_name",
	"userid",
	"user_pic",
	"publish_date",
	"language",
	"is_publish",
	"is_original",
	"authors",
}

var audioConsumedKeys = []string{
	"hash",
	"hash_128",
	"hash_320",
	"hash_flac",
	"hash_high",
	"hash_super",
	"hash_dolby_448",
	"hash_dolby_640",
	"hash_dolby_768",
	"hash_multichannel",
	"hash_vinylrecord",
	"filesize_128",
	"filesize_320",
	"filesize_flac",
	"filesize_high",
	"filesize_super",
	"filesize_dolby_448",
	"filesize_dolby_640",
	"filesize_dolby_768",
	"filesize_multichannel",
	"filesize_vinylrecord",
	"timelength",
	"timelength_128",
	"timelength_320",
	"timelength_flac",
	"timelength_high",
	"timelength_super",
	"timelength_dolby_448",
	"timelength_dolby_640",
	"timelength_dolby_768",
	"timelength_multichannel",
	"timelength_vinylrecord",
	"privilege",
	"privilege_128",
	"privilege_320",
	"privilege_flac",
	"privilege_high",
	"privilege_super",
	"privilege_dolby_448",
	"privilege_dolby_640",
	"privilege_dolby_768",
	"privilege_multichannel",
	"privilege_vinylrecord",
	"bitrate",
	"bitrate_flac",
	"bitrate_high",
	"bitrate_super",
	"bitrate_dolby_448",
	"bitrate_dolby_640",
	"bitrate_dolby_768",
	"bitrate_multichannel",
	"bitrate_vinylrecord",
	"pay_type",
	"fail_process",
	"old_cpy",
	"extname",
	"extname_super",
	"audio_id",
}

// providerExtension 深拷贝 root 后按上游路径删除已映射字段；空对象返回 nil。
func providerExtension(root any) json.RawMessage {
	raw := cloneJSONValue(root)
	jsonutil.DropConsumedKeys(raw, "audio_info.trans_param", catalog.ConsumedKeys...)
	jsonutil.DropConsumedKeys(raw, "audio_info", audioConsumedKeys...)
	jsonutil.DropConsumedKeys(raw, "album_info", "album_id", "album_name", "sizable_cover")
	jsonutil.DropConsumedKeys(raw, "", songConsumedKeys...)
	if obj, ok := raw.(map[string]any); ok && len(obj) == 0 {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	return b
}

// cloneJSONValue 递归复制 map/array，避免 DropConsumedKeys 改到调用方的 IR。
func cloneJSONValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[k] = cloneJSONValue(item)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = cloneJSONValue(item)
		}
		return out
	default:
		return v
	}
}
