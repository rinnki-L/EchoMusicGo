package album_dycover

// 动态专辑封面解码，逐行对齐 album_dycover.rs:53-104。只做协议解码：把响应
// 转成「专辑 id + 去重后的 http(s) 视频 URL 列表」；URL 原样保留（含签名，勿入库）。

import (
	"net/url"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 → *DynamicCover（无视频时 nil）。
func Convert(raw []byte, albumID uint64) (*DynamicCover, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	// 上游只判 status != 1 → business(error_code)。
	if w.Status != 1 {
		return nil, apierr.Business(w.ErrorCode)
	}
	if len(w.Data) == 0 {
		return nil, nil
	}
	var item wireItem
	if err := jsonutil.Decode(w.Data[0], &item); err != nil {
		return nil, apierr.Decode()
	}
	if item.Dycover == nil {
		return nil, nil
	}
	resolved := albumID
	if item.Base != nil && item.Base.AlbumID != nil {
		resolved = *item.Base.AlbumID
	}
	urls := videoURLs(item.Dycover)
	if len(urls) == 0 {
		return nil, nil
	}
	return &DynamicCover{AlbumID: strconv.FormatUint(resolved, 10), URLs: urls}, nil
}

// videoURLs 收集 h264_url 与 h264_backup_url，校验 http(s)+host+无凭据，去重。
func videoURLs(v *wireVideo) []string {
	var urls []string
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		parsed, err := url.Parse(raw)
		if err != nil {
			return
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return
		}
		if parsed.Host == "" || parsed.User != nil {
			return
		}
		for _, existing := range urls {
			if existing == raw {
				return
			}
		}
		urls = append(urls, raw)
	}
	if v.H264URL != nil {
		add(*v.H264URL)
	}
	for _, u := range v.H264BackupURL {
		add(u)
	}
	return urls
}
