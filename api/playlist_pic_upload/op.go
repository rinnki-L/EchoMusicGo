// Package playlist_pic_upload 对应上游 module/playlist_pic_upload.rs：
// 上传歌单封面 PNG 到固定图片服务（imgphp.kugou.com），返回文件名与 custom/ 引用。
// 该服务是 account-free HTTP，无需登录/签名；PNG 只做帧校验，不做图像解码。
package playlist_pic_upload

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistPicUpload,
		SnakeName:  "playlist_pic_upload",
		Upstream:   "module/playlist_pic_upload.rs",
		OriginHint: "imgphp.kugou.com /imageupload/stream.php",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_pic_upload 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "playlist_pic_upload 缺少图片上传能力")
			}
			return Execute(ctx, client, *query)
		},
	})
}

// MAXPngBytes 对齐 playlist_pic_upload.rs:12 的 8 MiB。
const MAXPngBytes = 8 * 1024 * 1024

// Query 对齐 playlist_pic_upload.rs:13-36（JsonQuery）。
type Query struct {
	PngBase64 string
	LocalDate string
}

// Client 只需要图片上传传输（*apiutil.Client 天然满足）。
type Client interface {
	UploadPlaylistPNG(ctx context.Context, png []byte, params map[string]string) ([]byte, error)
}

// Execute 对齐 playlist_pic_upload.rs:80-111。
func Execute(ctx context.Context, client Client, q Query) (*UploadedCover, error) {
	key, err := checksum(q.LocalDate)
	if err != nil {
		return nil, err
	}
	maxEncoded := (MAXPngBytes + 2) / 3 * 4
	if len(q.PngBase64) > maxEncoded {
		return nil, apierr.New(apierr.KindInput, "封面 PNG 不能超过 8 MB")
	}
	png, decErr := base64.StdEncoding.DecodeString(q.PngBase64)
	if decErr != nil {
		return nil, apierr.New(apierr.KindInput, "封面 PNG 编码无效")
	}
	if len(png) > MAXPngBytes || len(png) < 33 ||
		!bytes.HasPrefix(png, []byte("\x89PNG\r\n\x1a\n")) ||
		!bytes.Equal(png[8:12], []byte{0, 0, 0, 13}) ||
		!bytes.Equal(png[12:16], []byte("IHDR")) {
		return nil, apierr.New(apierr.KindInput, "请选择有效的 PNG 封面")
	}
	params := map[string]string{
		"type":         "custom",
		"extendName":   ".png",
		"md5":          key,
		"jsonResponse": "1",
	}
	raw, reqErr := client.UploadPlaylistPNG(ctx, png, params)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}

// checksum 对齐 util/image_upload.rs:5-42：本地日历日（8 位数字）→ md5(date+salt)。
func checksum(date string) (string, error) {
	if len(date) != 8 {
		return "", apierr.New(apierr.KindInput, "图片上传日期无效")
	}
	for i := 0; i < len(date); i++ {
		if date[i] < '0' || date[i] > '9' {
			return "", apierr.New(apierr.KindInput, "图片上传日期无效")
		}
	}
	year, _ := strconv.Atoi(date[0:4])
	month, _ := strconv.Atoi(date[4:6])
	day, _ := strconv.Atoi(date[6:8])
	leap := year%4 == 0 && (year%100 != 0 || year%400 == 0)
	days := []int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	if leap {
		days[1] = 29
	}
	if year == 0 || month < 1 || month > 12 || day == 0 || day > days[month-1] {
		return "", apierr.New(apierr.KindInput, "图片上传日期无效")
	}
	sum := md5.Sum([]byte(date + "hewry678WEK23D"))
	return hex.EncodeToString(sum[:]), nil
}

// validFileName 对齐 playlist_pic_upload.rs:60-68：≤255、`.png` 前缀且主体为字母数字/_-。
func validFileName(name string) bool {
	if len(name) > 255 {
		return false
	}
	if len(name) < 5 || name[len(name)-4:] != ".png" {
		return false
	}
	base := name[:len(name)-4]
	if base == "" {
		return false
	}
	for i := 0; i < len(base); i++ {
		b := base[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-') {
			return false
		}
	}
	return true
}
