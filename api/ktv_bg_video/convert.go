package ktv_bg_video

// KTV 背景视频解码，对齐 ktv_bg_video.rs:27-73。data 是对象数组；每行从
// mv_info.base / song_info.base / tracker_info / step_info 取字段。只有
// __status==1 且 tracker_info.status==1 时，tracker 里 h264/h265 的
// downurl + backupdownurl 才是有效 URL（MV 元数据、音频资源、hash 绝不作备选）。

import (
	"net/url"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 → []KtvVideo。
func Convert(raw []byte) ([]KtvVideo, error) {
	envelope, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := envelope.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	status, _ := jsonutil.Signed(obj["status"])
	errcode, _ := jsonutil.Signed(obj["errcode"])
	errorCode, _ := jsonutil.Signed(obj["error_code"])
	code := errcode
	if code == 0 {
		code = errorCode
	}
	if status < 0 {
		status = 0
	}
	if failure := apierr.Success(uint32(status), code); failure != nil {
		return nil, failure
	}
	data, _ := obj["data"].([]any)
	out := make([]KtvVideo, 0, len(data))
	for _, rowAny := range data {
		if row, ok := rowAny.(map[string]any); ok {
			out = append(out, convertRow(row))
		}
	}
	return out, nil
}

// convertRow 从一行 item 取字段。
func convertRow(row map[string]any) KtvVideo {
	base := nav(row, "mv_info", "base")
	song := nav(row, "song_info", "base")
	tracker, _ := nav(row, "tracker_info").(map[string]any)
	step := nav(row, "step_info")

	v := KtvVideo{
		SongID:            numOf(nav(song, "album_audio_id")),
		VideoID:           numOf(nav(base, "video_id")),
		DurationMS:        numOf(nav(base, "duration")),
		AudioStartMS:      numOf(nav(step, "audio_start_time")),
		AudioEndMS:        numOf(nav(step, "audio_end_time")),
		VideoStartMS:      numOf(nav(step, "hmv_start_time")),
		VideoEndMS:        numOf(nav(step, "hmv_end_time")),
		ProviderExtension: row,
	}
	if b, ok := jsonutil.Signed(nav(row, "is_backup_video")); ok {
		flag := b == 1
		v.Backup = &flag
	}
	if numOf(nav(row, "__status")) == 1 && numOf(nav(tracker, "status")) == 1 {
		v.URLs = trackerURLs(tracker)
	}
	return v
}

// trackerURLs 收集 h264/h265 的 downurl 与 backupdownurl，校验并去重。
func trackerURLs(tracker map[string]any) []string {
	var urls []string
	add := func(raw string) {
		if raw == "" {
			return
		}
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return
		}
		for _, existing := range urls {
			if existing == raw {
				return
			}
		}
		urls = append(urls, raw)
	}
	for _, codec := range []string{"h264", "h265"} {
		info := nav(tracker, codec, "info")
		if s, ok := nav(info, "downurl").(string); ok {
			add(s)
		}
		if backups, ok := nav(info, "backupdownurl").([]any); ok {
			for _, b := range backups {
				if s, ok := b.(string); ok {
					add(s)
				}
			}
		}
	}
	return urls
}

// nav 沿 key 逐层取值；任一层缺失返回 nil。
func nav(v any, keys ...string) any {
	for _, k := range keys {
		obj, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = obj[k]
	}
	return v
}

// numOf 读数值（int/float/字符串数字），缺省为 0。
func numOf(v any) uint64 {
	if n, ok := jsonutil.Signed(v); ok && n >= 0 {
		return uint64(n)
	}
	return 0
}
