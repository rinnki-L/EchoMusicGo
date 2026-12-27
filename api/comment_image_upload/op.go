// Package comment_image_upload 对应上游 module/comment_image_upload.rs：
// 评论配图两步上传——BSS auth（gateway bsstrackercdngz）→ bssul.service.kugou.com
// /v3/upload（multipart 语义，实际请求体是原图字节，bucket=cmtimg），校验
// x-bss-filename 与 x-bss-bucket 后返回 https://cmtimgbssdl.kugou.com/{filename}。
// 图片字节与 BSS 授权都不进入最终评论提交（评论只引用 URL）。
package comment_image_upload

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"strconv"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpCommentImageUpload, SnakeName: "comment_image_upload",
		Upstream: "module/comment_image_upload.rs", OriginHint: "gateway kugou / bssul.service.kugou.com (BSS)",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "comment_image_upload 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "comment_image_upload 缺少 BSS 上传能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// MaxImageBytes 对齐 comment_image_upload.rs:14。
const MaxImageBytes = 10 * 1024 * 1024

const (
	bucket          = "cmtimg"
	authURL         = "https://gateway.kugou.com/bsstrackercdngz/v1/upload/auth"
	uploadURL       = "https://bssul.service.kugou.com/v3/upload"
	uploadVerifyRaw = "3116cmtimg7915f8a960727876" // 对齐 rs:76 的 md5 输入
	cdnPrefix       = "https://cmtimgbssdl.kugou.com/"
)

// Query 是待上传的评论图片字节（上游 Query 为 Vec<u8>）。
type Query struct{ Image []byte }

// UploadResult 是上传成功后的图片 URL。
type UploadResult struct {
	URL string `json:"url"`
}

// Client 是 BSS 直传的最小能力（*apiutil.Client 天然满足）。
type Client interface {
	RequestCloudUpload(ctx context.Context, rawURL, method string, params map[string]string, authorization string, body []byte) ([]byte, error)
}

// Execute 对齐 comment_image_upload.rs:58-121。
func Execute(ctx context.Context, client Client, i apiutil.Identity, q Query) (*UploadResult, *apierr.ApiError) {
	if i.UserID == 0 || i.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录后再上传图片")
	}
	ext, apiErr := extension(q.Image)
	if apiErr != nil {
		return nil, apiErr
	}
	authParams := params(i)
	authParams["filename"] = ""
	authParams["method"] = "POST"
	authParams["loginType"] = "1"
	authParams["extranet"] = "1"
	authParams["version"] = "11440"
	authParams["buVerifyCode"] = md5Hex(uploadVerifyRaw)
	authParams["signature"] = apiutil.SignatureAndroid(authParams, nil)
	authRaw, err := client.RequestCloudUpload(ctx, authURL, "GET", authParams, "", nil)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	authData, apiErr := decodeData(authRaw)
	if apiErr != nil {
		return nil, apiErr
	}
	token := textField(authData, "authorization")
	if token == "" {
		return nil, apierr.Decode()
	}

	uploadParams := params(i)
	uploadParams["extendname"] = ext
	uploadParams["authorization"] = token
	uploadParams["use_ext"] = "1"
	uploadParams["body_empty"] = "1"
	uploadParams["signature"] = apiutil.SignatureAndroid(uploadParams, nil)
	raw, err := client.RequestCloudUpload(ctx, uploadURL, "POST", uploadParams, token, q.Image)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	data, apiErr := decodeData(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	filename := textField(data, "x-bss-filename")
	if filename == "" {
		return nil, apierr.Decode()
	}
	if textField(data, "x-bss-bucket") != bucket {
		return nil, apierr.Decode()
	}
	return &UploadResult{URL: cdnPrefix + filename}, nil
}

func params(i apiutil.Identity) map[string]string {
	return map[string]string{
		"bucket":     bucket,
		"userid":     strconv.FormatUint(i.UserID, 10),
		"token":      i.Token,
		"dfid":       i.DFID,
		"mid":        i.MID,
		"uuid":       i.UUID,
		"appid":      "3116",
		"clientver":  "11440",
		"clienttime": strconv.FormatUint(uint64(time.Now().Unix()), 10),
	}
}

// extension 对齐 comment_image_upload.rs:29-42：12 字节..10 MiB，JPEG/PNG/WebP。
func extension(data []byte) (string, *apierr.ApiError) {
	if len(data) < 12 || len(data) > MaxImageBytes {
		return "", apierr.New(apierr.KindInput, "图片为空或超过 10MB")
	}
	switch {
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "jpg", nil
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "png", nil
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "webp", nil
	default:
		return "", apierr.New(apierr.KindInput, "仅支持 JPG、PNG、WebP 图片")
	}
}

// decodeData 对齐 comment_image_upload.rs:43-57：成功返回 data 对象；失败时
// 优先保留服务端 message/msg/error_msg。
func decodeData(raw []byte) (map[string]any, *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.CoerceDecode(err)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		if parsed, err := jsonutil.Parse(raw); err == nil {
			if obj, ok := parsed.(map[string]any); ok {
				for _, key := range []string{"message", "msg", "error_msg"} {
					if text, ok := obj[key].(string); ok && text != "" {
						failure.Message = text
						break
					}
				}
			}
		}
		return nil, failure
	}
	data, _ := env.Data.(map[string]any)
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func textField(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	text, _ := data[key].(string)
	return text
}

func md5Hex(value string) string {
	sum := md5.Sum([]byte(value))
	return hex.EncodeToString(sum[:])
}
