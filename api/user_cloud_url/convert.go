package user_cloud_url

import (
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// convert 是纯函数：对齐 user_cloud_url.rs:63-88。
// backup_url 可为字符串或数组（过滤非字符串），其它形态视为空。
func convert(raw []byte) (*CloudSource, *apierr.ApiError) {
	var w wire
	if err := apiutil.Decode(raw, &w); err != nil {
		return nil, apierr.Coerce(err)
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}

	parsed, perr := jsonutil.Parse(w.Data)
	if perr != nil {
		return nil, apierr.Decode()
	}
	dataObj, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var d wireData
	if err := jsonutil.FromValue(dataObj, &d); err != nil {
		return nil, apierr.Decode()
	}

	var urls []string
	if d.URL == "" {
		urls = []string{}
	} else {
		urls = []string{d.URL}
	}

	var backup []string
	switch v := d.BackupURL.(type) {
	case string:
		backup = []string{v}
	case []any:
		backup = make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				backup = append(backup, s)
			}
		}
	default:
		backup = []string{}
	}

	extension := Remaining(dataObj, consumedKeys...)
	if extension == nil {
		// provider_extension 是 BTreeMap（非 Option），空时输出 {} 而不是 null。
		extension = map[string]any{}
	}

	return &CloudSource{
		URLs:              urls,
		BackupURLs:        backup,
		FileSizeBytes:     d.Size,
		Extension:         d.Extension,
		Hash:              d.Hash,
		ProviderExtension: extension,
	}, nil
}

// Remaining 复刻 user_cloud.Remaining 的语义（本包不依赖 user_cloud 传输构件，
// 只需这一浅层剔除，避免为一个纯函数拉入整个云盘列表包）。
func Remaining(obj map[string]any, consumed ...string) map[string]any {
	skip := make(map[string]struct{}, len(consumed))
	for _, key := range consumed {
		skip[key] = struct{}{}
	}
	out := make(map[string]any, len(obj))
	for key, value := range obj {
		if _, drop := skip[key]; drop {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
