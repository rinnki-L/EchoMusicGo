package user_avatar_upload

// 图片校验、上传日期校验和 multipart 装配：逐行对齐 user_avatar_upload.rs:41-84
// 与 util/image_upload.rs:4-41。全部是纯函数（不碰网络/时钟/文件）。

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"

	"probe/apierr"
)

// maxImageBytes 对齐 user_avatar_upload.rs:46：8 MiB。
const maxImageBytes = 8 * 1024 * 1024

// initialBoundary 对齐 user_avatar_upload.rs:62。
const initialBoundary = "EchoMusicAvatarBoundary"

// checksumSuffix 对齐 util/image_upload.rs:40 的固定后缀。
const checksumSuffix = "hewry678WEK23D"

// uploadPlan 是纯装配结果：上传体与 Content-Type。
type uploadPlan struct {
	body        []byte
	contentType string
	extension   string
}

// buildUpload 对齐 user_avatar_upload.rs:46-77：
// base64 长度上限 → 解码 → 非空/8 MiB → JPEG/PNG/GIF → 日期 checksum → multipart。
func buildUpload(q Query) (*uploadPlan, *apierr.ApiError) {
	// 上游先用 base64 文本长度做上界（LIMIT.div_ceil(3)*4），再解出字节复核。
	maxBase64 := (maxImageBytes + 2) / 3 * 4
	if len(q.ImageBase64) > maxBase64 {
		return nil, apierr.New(apierr.KindInput, "头像图片不能超过 8 MB")
	}
	image, err := base64.StdEncoding.DecodeString(q.ImageBase64)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "图片数据无效")
	}
	if len(image) == 0 || len(image) > maxImageBytes {
		return nil, apierr.New(apierr.KindInput, "头像图片不能超过 8 MB")
	}
	extension, mime, ok := detectImage(image)
	if !ok {
		return nil, apierr.New(apierr.KindInput, "请选择 JPEG、PNG 或 GIF 图片")
	}
	checksumValue, apiErr := Checksum(q.LocalDate)
	if apiErr != nil {
		return nil, apiErr
	}
	// 选择一个不出现在图片字节里的 boundary（对齐 .windows().any() 循环）。
	boundary := initialBoundary
	for bytes.Contains(image, []byte(boundary)) {
		boundary += "x"
	}

	var body bytes.Buffer
	writePart(&body, boundary, `Content-Disposition: form-data; name="type"`)
	body.WriteString("\r\nkugouicon\r\n")
	writePart(&body, boundary, `Content-Disposition: form-data; name="md5"`)
	body.WriteString("\r\n" + checksumValue + "\r\n")
	writePart(&body, boundary,
		fmt.Sprintf(`Content-Disposition: form-data; name="file"; filename="avatar.%s"`, extension))
	body.WriteString("Content-Type: " + mime + "\r\n\r\n")
	body.Write(image)
	body.WriteString("\r\n--" + boundary + "--\r\n")

	return &uploadPlan{
		body:        body.Bytes(),
		contentType: "multipart/form-data; boundary=" + boundary,
		extension:   extension,
	}, nil
}

// writePart 写 "--boundary\r\n<disposition>\r\n"（上游 format! 的等价字节）。
func writePart(body *bytes.Buffer, boundary, disposition string) {
	body.WriteString("--" + boundary + "\r\n")
	body.WriteString(disposition + "\r\n")
}

// detectImage 对齐 user_avatar_upload.rs:56-60 的魔数判定顺序。
func detectImage(image []byte) (extension, mime string, ok bool) {
	switch {
	case bytes.HasPrefix(image, []byte("\x89PNG\r\n\x1a\n")):
		return "png", "image/png", true
	case bytes.HasPrefix(image, []byte("GIF87a")) || bytes.HasPrefix(image, []byte("GIF89a")):
		return "gif", "image/gif", true
	case bytes.HasPrefix(image, []byte("\xff\xd8\xff")):
		return "jpg", "image/jpeg", true
	default:
		return "", "", false
	}
}

// Checksum 对齐 util/image_upload.rs:4-41：本地日期 YYYYMMDD 校验 + md5(date+suffix)。
// 固定向量：checksum("20261010") = "021afcfed35175f9a266fe68ccda4c29"
// （上游 tests/protocol.rs:96-103）。
func Checksum(date string) (string, *apierr.ApiError) {
	invalid := apierr.New(apierr.KindInput, "图片上传日期无效")
	if len(date) != 8 {
		return "", invalid
	}
	for i := 0; i < len(date); i++ {
		if date[i] < '0' || date[i] > '9' {
			return "", invalid
		}
	}
	year, err := strconv.Atoi(date[0:4])
	if err != nil {
		return "", invalid
	}
	month, err := strconv.Atoi(date[4:6])
	if err != nil {
		return "", invalid
	}
	day, err := strconv.Atoi(date[6:8])
	if err != nil {
		return "", invalid
	}
	leap := year%4 == 0 && (year%100 != 0 || year%400 == 0)
	days := [12]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	if leap {
		days[1] = 29
	}
	if year == 0 || month < 1 || month > 12 || day == 0 || day > days[month-1] {
		return "", invalid
	}
	sum := md5.Sum([]byte(date + checksumSuffix))
	return hex.EncodeToString(sum[:]), nil
}
