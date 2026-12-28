// Package user_cloud_upload 对应上游 module/user_cloud_upload.rs：云盘上传
// 五阶段（auth / initiate / part / complete / add）。1 MiB 分片、每阶段可取消、
// 写入不在此自动重试；Qt 侧拥有队列与限速。
//
// 传输边界：auth/initiate/part/complete 通过 apiutil.RequestCloudUpload 向 BSS
// 端点直传（对齐 request.rs:469-511）；add 阶段走 mcloud 加密信封。校验/分片/
// 参数装配全部在本包完成，测试用假传输断言请求形状。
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
	"time"

	"probe/api"
	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserCloudUpload,
		SnakeName:  "user_cloud_upload",
		Upstream:   "module/user_cloud_upload.rs",
		OriginHint: "gateway.kugou.com / bss*.kugou.com / mcloudservice (add)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_cloud_upload 查询类型不匹配")
			}
			mc, ok := c.(ModeClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_cloud_upload 缺少模式化传输能力")
			}
			ut, _ := c.(UploadTransport) // 可能为 nil：BSS 直传不可用
			dto, apiErr := Execute(ctx, mc, ut, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

const (
	bucket    = "musicclound"
	partBytes = 1024 * 1024
	// buVerifySalt 对齐 user_cloud_upload.rs:290-291 的固定串（md5 输入）。
	uploadVerifySalt = "8ae10344e9738dcb"
)

// Stage 取值。
const (
	StageAuth     = "auth"
	StageInitiate = "initiate"
	StagePart     = "part"
	StageComplete = "complete"
	StageAdd      = "add"
)

// newEnvelope 是测试缝：用例可用固定 seed 构造可解密的 add 请求体。
var newEnvelope = apiutil.NewPlaylistEnvelope

// Transfer 对齐 user_cloud_upload.rs:33-38。
type Transfer struct {
	Host          string `json:"host"`
	Authorization string `json:"authorization"`
	UploadID      string `json:"upload_id"`
}

// CloudFile 对齐 user_cloud_upload.rs:40-50。
type CloudFile struct {
	Name         string `json:"name"`
	Ext          string `json:"ext"`
	AuthorName   string `json:"author_name"`
	Hash         string `json:"hash"`
	HashStd      string `json:"hash_std"`
	AudioID      uint64 `json:"audio_id"`
	AlbumAudioID uint64 `json:"album_audio_id"`
	Size         uint64 `json:"size"`
	Timelen      uint64 `json:"timelen"`
}

// Query 是五阶段的合并入参（stage 区分）。字段只在对应阶段生效。
type Query struct {
	Stage         string
	Hash          string
	Ext           string
	Authorization string
	Transfer      Transfer
	Data          string
	Part          uint32
	Parts         uint32
	File          CloudFile
}

// ModeClient 是 add 阶段需要的模式化传输（apiutil.Client 天然满足）。
type ModeClient interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// UploadTransport 是向 BSS 端点直传的最小能力（*apiutil.Client 天然满足）。
type UploadTransport interface {
	RequestCloudUpload(ctx context.Context, rawURL, method string, params map[string]string, authorization string, body []byte) ([]byte, error)
}

// Execute 对齐 user_cloud_upload.rs:137-250。add 阶段返回 *AddData，其余返回 *BssData。
func Execute(ctx context.Context, client ModeClient, ut UploadTransport, id apiutil.Identity, q Query) (any, *apierr.ApiError) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if q.Stage == StageAdd {
		return ExecuteAdd(ctx, client, id, q.File)
	}

	rawURL, method, params, authorization, body, apiErr := buildStage(id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	if ut == nil {
		// 只有测试替身可能缺该能力；生产 *apiutil.Client 始终满足。
		return nil, apierr.New(apierr.KindUnsupported, "云盘上传需要外部 BSS 传输，当前版本不支持")
	}
	params["signature"] = apiutil.SignatureAndroid(params, nil)
	raw, err := ut.RequestCloudUpload(ctx, rawURL, method, params, authorization, body)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	return ConvertBss(raw)
}

// buildStage 校验并装配各阶段的 URL/method/params/authorization/body。
func buildStage(id apiutil.Identity, q Query) (rawURL, method string, params map[string]string, authorization string, body []byte, apiErr *apierr.ApiError) {
	switch q.Stage {
	case StageAuth:
		p, err := stageParams(id, q.Hash)
		if err != nil {
			return "", "", nil, "", nil, err
		}
		p["method"] = "POST"
		p["loginType"] = "1"
		p["extranet"] = "1"
		p["buVerifyCode"] = md5HexStr("3116" + bucket + uploadVerifySalt)
		return "https://gateway.kugou.com/bsstrackercdngz/v1/upload/auth", http.MethodGet, p, "", nil, nil
	case StageInitiate:
		if q.Ext == "" || !isAlnum(q.Ext) || q.Authorization == "" {
			return "", "", nil, "", nil, apierr.New(apierr.KindInput, "上传格式或授权无效")
		}
		p, err := stageParams(id, q.Hash)
		if err != nil {
			return "", "", nil, "", nil, err
		}
		p["ssl"] = "1"
		p["extendname"] = q.Ext
		p["authorization"] = q.Authorization
		return "https://bssulbig.kugou.com/v2/multipart/initiate/music", http.MethodPost, p, q.Authorization, nil, nil
	case StagePart:
		p, err := stageParams(id, q.Hash)
		if err != nil {
			return "", "", nil, "", nil, err
		}
		host, herr := addTransfer(p, q.Transfer)
		if herr != nil {
			return "", "", nil, "", nil, herr
		}
		p["partnumber"] = strconv.FormatUint(uint64(q.Part), 10)
		p["body_empty"] = "1"
		partBody, perr := decodePart(q.Data, q.Part)
		if perr != nil {
			return "", "", nil, "", nil, perr
		}
		return host + "/v3/multipart/upload", http.MethodPost, p, q.Transfer.Authorization, partBody, nil
	case StageComplete:
		if q.Parts == 0 || q.Parts > 100 {
			return "", "", nil, "", nil, apierr.New(apierr.KindInput, "无效的上传分片数")
		}
		p, err := stageParams(id, q.Hash)
		if err != nil {
			return "", "", nil, "", nil, err
		}
		host, herr := addTransfer(p, q.Transfer)
		if herr != nil {
			return "", "", nil, "", nil, herr
		}
		p["partnumber"] = strconv.FormatUint(uint64(q.Parts), 10)
		p["md5"] = strings.ToLower(q.Hash)
		p["if_id3"] = "1"
		return host + "/v3/multipart/complete", http.MethodPost, p, q.Transfer.Authorization, nil, nil
	default:
		return "", "", nil, "", nil, apierr.New(apierr.KindInput, "未知的上传阶段")
	}
}

func stageParams(id apiutil.Identity, hash string) (map[string]string, *apierr.ApiError) {
	if err := ValidateHash(hash); err != nil {
		return nil, err
	}
	return map[string]string{
		"bucket":     bucket,
		"filename":   strings.ToLower(hash),
		"version":    "11440",
		"userid":     strconv.FormatUint(id.UserID, 10),
		"token":      id.Token,
		"dfid":       id.DFID,
		"mid":        id.MID,
		"uuid":       id.GUID,
		"appid":      "3116",
		"clientver":  "11440",
		"clienttime": strconv.FormatUint(uint64(time.Now().Unix()), 10),
	}, nil
}

// host 对齐 user_cloud_upload.rs:92-135：只接受 https BSS 主机。
func host(value string) (string, *apierr.ApiError) {
	raw := value
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", apierr.New(apierr.KindDecode, "无效的云盘上传地址")
	}
	name := strings.ToLower(u.Hostname())
	if name == "" {
		return "", apierr.New(apierr.KindDecode, "无效的云盘上传地址")
	}
	node := ""
	if strings.HasSuffix(name, ".service.kugou.com") {
		node = strings.TrimSuffix(name, ".service.kugou.com")
	} else if strings.HasSuffix(name, ".kugou.com") {
		node = strings.TrimSuffix(name, ".kugou.com")
	}
	if (u.Scheme != "http" && u.Scheme != "https") ||
		node == "" || !strings.HasPrefix(node, "bss") || strings.HasSuffix(node, "-") ||
		len(node) > 63 || !isHostLabel(node) ||
		(u.Port() != "" && u.Port() != "443") ||
		u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") {
		return "", apierr.New(apierr.KindDecode, "无效的云盘上传地址")
	}
	return "https://" + name, nil
}

func addTransfer(p map[string]string, transfer Transfer) (string, *apierr.ApiError) {
	if transfer.Authorization == "" || transfer.UploadID == "" {
		return "", apierr.New(apierr.KindInput, "上传会话不完整")
	}
	p["authorization"] = transfer.Authorization
	p["upload_id"] = transfer.UploadID
	return host(transfer.Host)
}

// decodePart 对齐 user_cloud_upload.rs:148-162：1..100、base64、≤1 MiB。
func decodePart(data string, part uint32) ([]byte, *apierr.ApiError) {
	if part < 1 || part > 100 || len(data) > (partBytes+2)/3*4 {
		return nil, apierr.New(apierr.KindInput, "无效的上传分片")
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "无效的上传分片编码")
	}
	if len(decoded) == 0 || len(decoded) > partBytes {
		return nil, apierr.New(apierr.KindInput, "无效的上传分片大小")
	}
	return decoded, nil
}

// executeAdd 已合并到 ExecuteAdd（add 阶段走 mcloud 加密信封）。

// ExecuteAdd 是 add 阶段的公开入口（返回 AddData，供服务层直接调用）。
func ExecuteAdd(ctx context.Context, client ModeClient, id apiutil.Identity, file CloudFile) (*AddData, *apierr.ApiError) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if err := ValidateHash(file.Hash); err != nil {
		return nil, err
	}
	if file.HashStd != "" {
		if err := ValidateHash(file.HashStd); err != nil {
			return nil, err
		}
	}
	value := map[string]any{
		"name":           file.Name,
		"ext":            file.Ext,
		"author_name":    file.AuthorName,
		"hash":           file.Hash,
		"hash_std":       file.HashStd,
		"audio_id":       file.AudioID,
		"album_audio_id": file.AlbumAudioID,
		"size":           file.Size,
		"timelen":        file.Timelen,
		"bitrate":        4,
	}
	envelope, err := newEnvelope(map[string]any{"data": []any{value}, "list_ver": 0}, id.UserID, id.Token)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	now := uint64(time.Now().Unix())
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginMcloud,
		Path:   "/v1/add_files",
		Method: http.MethodPost,
		Params: user_cloud.TransportParams(id, now, upperASCII(envelope.Portrait)),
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
	decrypted, derr := user_cloud.DecryptOrPlain(envelope, raw)
	if derr != nil {
		return nil, derr
	}
	return ConvertAdd(decrypted)
}

// ValidateHash 对齐 user_cloud_upload.rs:126-131：云盘音频指纹必须是
// 32 位十六进制（大小写均可）。user_cloud_match 复用同一校验。
func ValidateHash(hash string) *apierr.ApiError {
	if len(hash) != 32 {
		return apierr.New(apierr.KindInput, "无效的音频指纹")
	}
	for i := 0; i < len(hash); i++ {
		if !isHexDigit(hash[i]) {
			return apierr.New(apierr.KindInput, "无效的音频指纹")
		}
	}
	return nil
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isAlnum(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z') {
			return false
		}
	}
	return true
}

func isHostLabel(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b == '-') {
			return false
		}
	}
	return true
}

func md5HexStr(s string) string {
	sum := md5.Sum([]byte(s))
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
