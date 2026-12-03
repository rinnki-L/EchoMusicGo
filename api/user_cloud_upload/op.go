package user_cloud_upload

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/cloudlist"
	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserCloudUpload,
		SnakeName:  "user_cloud_upload",
		Upstream:   "module/user_cloud_upload.rs",
		OriginHint: "mcloudservice /v1/add_files + BSS upload.*.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_cloud_upload 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_cloud_upload 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// BUCKET 对齐 user_cloud_upload.rs:15。
const BUCKET = "musicclound"

// PART_BYTES 对齐 user_cloud_upload.rs:16：单分片上限 1 MiB。
const PART_BYTES = 1024 * 1024

// Query 对齐 user_cloud_upload.rs:17-42 的 tagged enum
// （stage = auth|initiate|part|complete|add）。Go 无 tagged union，用 Stage 分派。
type Query struct {
	Stage         string
	Hash          string
	Ext           string
	Authorization string
	Transfer      *Transfer
	Data          string
	Part          uint32
	Parts         uint32
	File          *CloudFile
}

// Client 需要 request_mcloud 的模式化传输（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// UploadClient 是 BSS 上传专用传输（对齐 request_cloud_upload，request.rs:464-496）：
// 向调用方给定的外部 kugou.com 上传地址发请求。apiutil 目前未提供该能力，
// 需要上层注入；缺失时 BSS 阶段返回 unsupported。
type UploadClient interface {
	Client
	RequestCloudUpload(ctx context.Context, url, method string, params map[string]string, authorization string, body []byte) ([]byte, error)
}

// 测试缝。
var (
	newEnvelope = apiutil.NewPlaylistEnvelope
	nowSeconds  = func() uint64 { return cloudlist.NowSeconds() }
)

// Execute 对齐 user_cloud_upload.rs:191-336：Add 走 mcloud 信封，其余四阶段走 BSS。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (any, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	switch q.Stage {
	case "add":
		return executeAdd(ctx, client, id, q)
	case "auth", "initiate", "part", "complete":
		upload, ok := client.(UploadClient)
		if !ok {
			return nil, apierr.New(apierr.KindUnsupported, "云盘上传 BSS 传输未接入（需要外部上传地址的传输能力）")
		}
		return executeBSS(ctx, upload, id, q)
	default:
		return nil, apierr.New(apierr.KindInput, "未知的云盘上传阶段")
	}
}

// executeAdd 对齐 user_cloud_upload.rs:197-245：加入云盘（mcloud /v1/add_files）。
func executeAdd(ctx context.Context, client Client, id apiutil.Identity, q Query) (any, error) {
	file := q.File
	if file == nil {
		return nil, apierr.New(apierr.KindInput, "云盘上传文件无效")
	}
	if apiErr := ValidateHash(file.Hash); apiErr != nil {
		return nil, apiErr
	}
	if file.HashStd != "" {
		if apiErr := ValidateHash(file.HashStd); apiErr != nil {
			return nil, apiErr
		}
	}
	// serde_json::to_value(file) 后追加 bitrate=4（user_cloud_upload.rs:202-203）。
	value := map[string]any{
		"name":           file.Name,
		"ext":            file.Ext,
		"author_name":    file.AuthorName,
		"hash":           file.Hash,
		"hash_std":       file.HashStd,
		"audio_id":       file.AudioID,
		"album_audio_id": file.AlbumAudioID,
		"size":           file.Size,
		"timelen":        file.TimeLen,
		"bitrate":        4,
	}
	body := map[string]any{"data": []any{value}, "list_ver": 0}
	envelope, err := newEnvelope(body, id.UserID, id.Token)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginMcloud,
		Path:   "/v1/add_files",
		Method: http.MethodPost,
		Params: user_cloud.TransportParams(id, nowSeconds(), upperASCII(envelope.Portrait)),
		Body:   envelope.Body,
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"kg-rc":        "1",
			"kg-rec":       "1",
			"kg-thash":     "5d816a0",
			"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
		},
	}
	raw, rerr := client.RequestEndpointMode(ctx, id, ep, user_cloud.McloudMode)
	if rerr != nil {
		return nil, apierr.Coerce(rerr)
	}
	plain, apiErr := user_cloud.DecryptOrPlain(envelope, raw)
	if apiErr != nil {
		return nil, apiErr
	}
	data, apiErr := convertAdd(plain)
	if apiErr != nil {
		return nil, apiErr
	}
	return data, nil
}

// executeBSS 对齐 user_cloud_upload.rs:246-336：BSS 上传四阶段请求组装。
func executeBSS(ctx context.Context, upload UploadClient, id apiutil.Identity, q Query) (any, error) {
	var (
		endpointURL   string
		method        string
		authorization string
		params        map[string]string
		body          []byte
	)

	switch q.Stage {
	case "auth":
		p, apiErr := bssParams(id, q.Hash)
		if apiErr != nil {
			return nil, apiErr
		}
		p["method"] = "POST"
		p["loginType"] = "1"
		p["extranet"] = "1"
		p["buVerifyCode"] = md5Hex([]byte("3116" + BUCKET + "8ae10344e9738dcb"))
		endpointURL = "https://gateway.kugou.com/bsstrackercdngz/v1/upload/auth"
		method = http.MethodGet
		params = p

	case "initiate":
		if q.Ext == "" || !isASCIIAlnum(q.Ext) || q.Authorization == "" {
			return nil, apierr.New(apierr.KindInput, "上传格式或授权无效")
		}
		p, apiErr := bssParams(id, q.Hash)
		if apiErr != nil {
			return nil, apiErr
		}
		p["ssl"] = "1"
		p["extendname"] = q.Ext
		p["authorization"] = q.Authorization
		endpointURL = "http://bssulbig.kugou.com/v2/multipart/initiate/music"
		method = http.MethodPost
		params = p
		authorization = q.Authorization

	case "part":
		p, apiErr := bssParams(id, q.Hash)
		if apiErr != nil {
			return nil, apiErr
		}
		host, apiErr := addTransfer(p, q.Transfer)
		if apiErr != nil {
			return nil, apiErr
		}
		p["partnumber"] = strconv.FormatUint(uint64(q.Part), 10)
		p["body_empty"] = "1"
		chunk, apiErr := decodePart(q.Data, q.Part)
		if apiErr != nil {
			return nil, apiErr
		}
		endpointURL = host + "/v3/multipart/upload"
		method = http.MethodPost
		params = p
		authorization = q.Transfer.Authorization
		body = chunk

	case "complete":
		if q.Parts == 0 || q.Parts > 100 {
			return nil, apierr.New(apierr.KindInput, "无效的上传分片数")
		}
		p, apiErr := bssParams(id, q.Hash)
		if apiErr != nil {
			return nil, apiErr
		}
		host, apiErr := addTransfer(p, q.Transfer)
		if apiErr != nil {
			return nil, apiErr
		}
		p["partnumber"] = strconv.FormatUint(uint64(q.Parts), 10)
		p["md5"] = strings.ToLower(q.Hash)
		p["if_id3"] = "1"
		endpointURL = host + "/v3/multipart/complete"
		method = http.MethodPost
		params = p
		authorization = q.Transfer.Authorization
	}

	// upstream 对 BSS 阶段一律用空 body 计算 android 签名（user_cloud_upload.rs:330-331）。
	params["signature"] = apiutil.SignatureAndroid(params, []byte{})

	raw, err := upload.RequestCloudUpload(ctx, endpointURL, method, params, authorization, body)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	data, apiErr := convertBSS(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return data, nil
}

// bssParams 对齐 user_cloud_upload.rs:132-147。
func bssParams(id apiutil.Identity, hash string) (map[string]string, *apierr.ApiError) {
	if apiErr := ValidateHash(hash); apiErr != nil {
		return nil, apiErr
	}
	return map[string]string{
		"bucket":     BUCKET,
		"filename":   strings.ToLower(hash),
		"version":    "11440",
		"userid":     strconv.FormatUint(id.UserID, 10),
		"token":      id.Token,
		"dfid":       id.DFID,
		"mid":        id.MID,
		"uuid":       id.GUID,
		"appid":      "3116",
		"clientver":  "11440",
		"clienttime": strconv.FormatUint(nowSeconds(), 10),
	}, nil
}

// addTransfer 对齐 user_cloud_upload.rs:168-178。
func addTransfer(params map[string]string, transfer *Transfer) (string, *apierr.ApiError) {
	if transfer == nil || transfer.Authorization == "" || transfer.UploadID == "" {
		return "", apierr.New(apierr.KindInput, "上传会话不完整")
	}
	params["authorization"] = transfer.Authorization
	params["upload_id"] = transfer.UploadID
	return host(transfer.Host)
}

// host 对齐 user_cloud_upload.rs:148-167：只接受 *.kugou.com、无 userinfo/query/
// fragment、路径为根的上传地址。
func host(value string) (string, *apierr.ApiError) {
	candidate := value
	if !strings.Contains(candidate, "://") {
		candidate = "http://" + candidate
	}
	parsed, err := url.Parse(candidate)
	if err != nil {
		return "", apierr.New(apierr.KindDecode, "无效的云盘上传地址")
	}
	name := parsed.Hostname()
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", apierr.New(apierr.KindDecode, "无效的云盘上传地址")
	}
	if name == "" || !strings.HasSuffix(name, ".kugou.com") ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Path != "" && parsed.Path != "/") {
		return "", apierr.New(apierr.KindDecode, "无效的云盘上传地址")
	}
	return strings.TrimRight(candidate, "/"), nil
}

// decodePart 对齐 user_cloud_upload.rs:179-190：分片号 1..=100，base64 长度与
// 解码后字节数都受限。
func decodePart(data string, part uint32) ([]byte, *apierr.ApiError) {
	const maxEncoded = (PART_BYTES + 2) / 3 * 4 // = ceil(PART_BYTES/3)*4（对齐 upstream div_ceil*4）
	if part < 1 || part > 100 || len(data) > maxEncoded {
		return nil, apierr.New(apierr.KindInput, "无效的上传分片")
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "无效的上传分片编码")
	}
	if len(decoded) == 0 || len(decoded) > PART_BYTES {
		return nil, apierr.New(apierr.KindInput, "无效的上传分片大小")
	}
	return decoded, nil
}

func isASCIIAlnum(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func upperASCII(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}
