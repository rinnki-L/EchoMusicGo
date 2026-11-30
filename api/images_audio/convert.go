package images_audio

import (
	"encoding/json"
	"net/url"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Vec<Vec<ArtistImages>>。对齐 images_audio.rs:113-158。
// 外层分组保留请求顺序（含空分组）；分类 key 与服务端顺序原样保留。
func Convert(raw []byte) ([][]ArtistImages, error) {
	var env jsonutil.Envelope[[][]wireArtist]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status != 1 {
		return nil, apierr.Business(env.ErrorCode)
	}
	out := make([][]ArtistImages, 0, len(env.Data))
	for _, group := range env.Data {
		artists := make([]ArtistImages, 0, len(group))
		for _, artist := range group {
			artists = append(artists, ArtistImages{
				ArtistID:         artist.AuthorID,
				Name:             artist.AuthorName,
				PublishStatus:    artist.IsPublish,
				ResourceHash:     artist.ResHash,
				Avatar:           artist.Avatar,
				AvatarURL:        imageURL(artist.SizableAvatar),
				AudioPublishDate: artist.AudioPublishDate,
				Images:           decodeImages(artist.Imgs),
			})
		}
		out = append(out, artists)
	}
	return out, nil
}

// decodeImages 对齐 images_audio.rs:132-153 的 optional_map 语义：
// 非对象 → 空 map；单条不可解析（含 null）→ 空列表，其余条目保留。
func decodeImages(raw json.RawMessage) map[string][]Portrait {
	images := map[string][]Portrait{}
	if len(raw) == 0 {
		return images
	}
	value, err := jsonutil.Parse(raw)
	if err != nil {
		return images
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return images
	}
	for kind, entry := range obj {
		images[kind] = decodePortraits(entry)
	}
	return images
}

// decodePortraits 对齐 Option<Vec<WirePortrait>>：坏值/非数组 → 空列表，
// 数组元素严格（jsonutil.List）。
func decodePortraits(entry any) []Portrait {
	list := make([]Portrait, 0)
	portraits, err := jsonutil.List[wirePortrait](entry)
	if err != nil {
		return list
	}
	for _, p := range portraits {
		list = append(list, Portrait{
			ID:          p.ID,
			FileHash:    p.FileHash,
			URL:         imageURL(p.SizablePortrait),
			Filename:    p.Filename,
			PublishTime: p.PublishTime,
			Source:      p.Source,
		})
	}
	return list
}

// imageURL 对齐 images_audio.rs:105-112：trim、http:// 强制升 https、只收
// 合法 https（scheme 精确、host 非空）。失败 → nil，不连坐整行。
func imageURL(value *string) *string {
	if value == nil {
		return nil
	}
	cleaned := strings.TrimSpace(*value)
	if strings.HasPrefix(cleaned, "http://") {
		cleaned = "https://" + cleaned[len("http://"):]
	}
	parsed, err := url.Parse(cleaned)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" {
		return nil
	}
	return &cleaned
}
