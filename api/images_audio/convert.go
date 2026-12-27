package images_audio

// 解码逐行对齐 module/images_audio.rs 的 convert / image_url。

import (
	"encoding/json"
	"net/url"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → 按请求资源分组的歌手图片。对齐 convert(bytes)。
// 只判 status != 1 → business(error_code)（与 success() 不同，error_code 非零但
// status==1 时仍成功）。
func Convert(raw []byte) ([][]ArtistImages, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, decodeEnvelopeError(raw)
	}
	if w.Status != 1 {
		return nil, apierr.Business(w.ErrorCode)
	}
	out := make([][]ArtistImages, 0, len(w.Data))
	for _, group := range w.Data {
		artists := make([]ArtistImages, 0, len(group))
		for _, a := range group {
			artists = append(artists, convertArtist(a))
		}
		out = append(out, artists)
	}
	return out, nil
}

func convertArtist(a wireArtist) ArtistImages {
	return ArtistImages{
		ArtistID:         a.AuthorID,
		Name:             a.AuthorName,
		PublishStatus:    a.IsPublish,
		ResourceHash:     a.ResHash,
		Avatar:           a.Avatar,
		AvatarURL:        imageURL(a.SizableAvatar),
		AudioPublishDate: a.AudioPublishDate,
		Images:           convertImages(a.Imgs),
	}
}

// convertImages 对齐 optional_map + unwrap_or_default：非对象 → 空 map；每个键
// 值为 null / 非数组 / 含坏元素 → 空列表；正常数组逐项解码。
func convertImages(raw json.RawMessage) map[string][]Portrait {
	out := make(map[string][]Portrait)
	if len(raw) == 0 {
		return out
	}
	ir, err := jsonutil.Parse(raw)
	if err != nil {
		return out
	}
	obj, ok := ir.(map[string]any)
	if !ok {
		return out
	}
	for kind, val := range obj {
		portraits := make([]Portrait, 0)
		if arr, ok := val.([]any); ok {
			good := true
			for _, e := range arr {
				var wp wirePortrait
				if err := jsonutil.FromValue(e, &wp); err != nil {
					good = false
					break
				}
				portraits = append(portraits, portraitFromWire(wp))
			}
			if !good {
				portraits = make([]Portrait, 0)
			}
		}
		out[kind] = portraits
	}
	return out
}

func portraitFromWire(p wirePortrait) Portrait {
	return Portrait{
		ID:          p.ID,
		FileHash:    p.FileHash,
		URL:         imageURL(p.SizablePortrait),
		Filename:    p.Filename,
		PublishTime: p.PublishTime,
		Source:      p.Source,
	}
}

// imageURL 对齐 image_url：trim → http:// 前缀改 https:// → 解析后要求
// scheme==https 且 host 存在，否则 nil。
func imageURL(value *string) *string {
	if value == nil {
		return nil
	}
	v := strings.TrimSpace(*value)
	if rest, ok := strings.CutPrefix(v, "http://"); ok {
		v = "https://" + rest
	}
	parsed, err := url.Parse(v)
	if err != nil {
		return nil
	}
	if parsed.Scheme != "https" || parsed.Host == "" {
		return nil
	}
	return &v
}

// decodeEnvelopeError 对齐 decode_envelope(bytes, "error_code")：解码失败时，
// 若 error_code 非零或 status==0，则还原为业务错误；否则保持解码错误。
func decodeEnvelopeError(raw []byte) *apierr.ApiError {
	ir, err := jsonutil.Parse(raw)
	if err != nil {
		return apierr.Decode()
	}
	obj, ok := ir.(map[string]any)
	if !ok {
		return apierr.Decode()
	}
	var code int64
	hasCode := false
	if v, ok := obj["error_code"]; ok {
		if c, ok := jsonutil.Signed(v); ok {
			code, hasCode = c, true
		}
	}
	rejected := false
	if v, ok := obj["status"]; ok {
		if s, ok := jsonutil.Unsigned(v); ok && s == 0 {
			rejected = true
		}
	}
	if (hasCode && code != 0) || rejected {
		return apierr.Business(code)
	}
	return apierr.Decode()
}
