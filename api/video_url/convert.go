package video_url

import (
	"encoding/json"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

type wireURL struct {
	DownURL       string         `json:"downurl"`
	BackupDownURL []string       `json:"backupdownurl"`
	FileSize      *uint64        `json:"filesize"`
	Extension     map[string]any `json:"-"`
}

// Convert 对齐 video_url.rs:42-56：data 是按 hash 索引的映射，取大小写不敏感匹配项；
// status 成功判定用 request::success(status, 0)。
func Convert(raw []byte, hash string) (*VideoUrl, error) {
	var env struct {
		Status     uint32                     `json:"status"`
		Data       map[string]json.RawMessage `json:"data"`
		Privileges map[string]json.RawMessage `json:"privileges"`
	}
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, 0); failure != nil {
		return nil, failure
	}
	for k, rawURL := range env.Data {
		if !strings.EqualFold(k, hash) {
			continue
		}
		root, err := jsonutil.Parse(rawURL)
		if err != nil {
			return nil, apierr.Decode()
		}
		obj, ok := root.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		var w wireURL
		if err := jsonutil.FromValue(obj, &w); err != nil {
			return nil, apierr.Decode()
		}
		ext := map[string]any{}
		for key, value := range obj {
			switch key {
			case "downurl", "backupdownurl", "filesize":
				continue
			}
			ext[key] = value
		}
		return &VideoUrl{
			URL:        w.DownURL,
			BackupURLs: w.BackupDownURL,
			SizeBytes:  w.FileSize,
			Privilege:  env.Privileges[k],
			Extension:  ext,
		}, nil
	}
	return nil, nil
}
