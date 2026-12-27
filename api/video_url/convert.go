package video_url

import (
	"encoding/json"
	"strings"

	"probe/api/videokit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 video_url.rs:38-54。status 严格（scalar），
// data/privileges 缺失即空；按 hash 大小写不敏感匹配第一条直链。
func Convert(raw []byte, hash string) (*VideoURL, error) {
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	statusValue, present := obj["status"]
	status, ok := jsonutil.Unsigned(statusValue)
	if !present || !ok {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(uint32(status), 0); failure != nil {
		return nil, failure
	}
	data, _ := obj["data"].(map[string]any)
	privileges, _ := obj["privileges"].(map[string]any)
	for key, value := range data {
		if !strings.EqualFold(key, hash) {
			continue
		}
		urlObj, ok := value.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		var w wireURL
		if err := jsonutil.FromValue(value, &w); err != nil {
			return nil, apierr.Decode()
		}
		videokit.FillExtension(urlObj, &w)
		backups, err := jsonutil.List[string](w.BackupDownURL)
		if err != nil {
			return nil, apierr.Decode()
		}
		var privilege json.RawMessage
		if rawPriv, ok := privileges[key]; ok {
			if encoded, err := json.Marshal(rawPriv); err == nil {
				privilege = encoded
			}
		}
		return &VideoURL{
			URL:        w.DownURL,
			BackupURLs: backups,
			SizeBytes:  w.Filesize,
			Privilege:  privilege,
			Extension:  w.Extension,
		}, nil
	}
	// 上游 Ok(None)：未命中返回 nil DTO。
	return nil, nil
}
