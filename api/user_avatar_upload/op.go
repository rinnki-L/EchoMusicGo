// Package user_avatar_upload 对应上游 crates/echo-api/src/module/user_avatar_upload.rs：
// 头像 multipart 上传（固定图片服务 host，无身份/签名/cookie）。
//
// 账号变更属于调用方（user_update_avatar）：本端点只上传文件并返回服务端文件名。
// apiutil 目前没有「外部图片上传」传输能力（上传目标是固定的 imgphp.kugou.com，
// 不走 Endpoint 签名通路），因此与云盘 user_cloud_upload 的 BSS 阶段同一先例：
// 在校验完图片之后明确返回 KindUnsupported，不假装上传成功。
package user_avatar_upload

import (
	"context"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserAvatarUpload,
		SnakeName:  "user_avatar_upload",
		Upstream:   "module/user_avatar_upload.rs",
		OriginHint: "imgphp.kugou.com/imageupload/post.php（multipart，无签名）",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_avatar_upload 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, c, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 user_avatar_upload.rs:10-14（上游 deny_unknown_fields）：
// image_base64 是整张图片的 base64，local_date 是本地日期 YYYYMMDD。
type Query struct {
	ImageBase64 string
	LocalDate   string
}

// Client 是 RequestEndpoint 的最小接口（api.Client 天然满足）。
// 本端点实际只在 UploadClient 可用时发送上传请求。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// UploadClient 是图片服务上传专用传输（对齐 request.rs:709-719 upload_avatar）：
// 向固定的外部图片 host POST multipart。apiutil 未提供该能力，需要上层注入；
// 缺失时返回 unsupported（同 user_cloud_upload 的 BSS 阶段）。
type UploadClient interface {
	Client
	UploadAvatar(ctx context.Context, body []byte, contentType string) ([]byte, error)
}

// Upload 对齐 user_avatar_upload.rs:24-27：服务端返回的头像文件名。
type Upload struct {
	FileName string `json:"file_name"`
}

// Execute 对齐 user_avatar_upload.rs:41-84：
// 账号校验 → 图片校验/multipart 装配 → 上传（未接入 → unsupported）→ UploadedFile。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Upload, *apierr.ApiError) {
	if apiErr := requireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	plan, apiErr := buildUpload(q)
	if apiErr != nil {
		return nil, apiErr
	}
	uploader, ok := client.(UploadClient)
	if !ok {
		return nil, apierr.New(apierr.KindUnsupported,
			"头像上传传输未接入（需要图片服务上传能力）")
	}
	raw, err := uploader.UploadAvatar(ctx, plan.body, plan.contentType)
	if err != nil {
		return nil, asAPIError(err)
	}
	file, apiErr := UploadedFile(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return &Upload{FileName: file}, nil
}

// requireAccount 对齐 util/user_protocol.rs:10-15：固定文案「请先登录」。
func requireAccount(id apiutil.Identity) *apierr.ApiError {
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return nil
}

// asAPIError 保留 ApiError，其余按传输失败处理（上传响应不经过信封解码）。
func asAPIError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
