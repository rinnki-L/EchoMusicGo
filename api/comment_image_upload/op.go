// Package comment_image_upload 是评论配图上传端点（上游 module/comment_image_upload.rs）。
// 图片上传依赖外部 BSS 传输（与 user_avatar_upload 同源），本仓库尚未接入，按既有先例
// 显式返回 KindUnsupported，不伪造成功、不为它引入新依赖。
package comment_image_upload

import (
	"context"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpCommentImageUpload, SnakeName: "comment_image_upload",
		Upstream: "module/comment_image_upload.rs", OriginHint: "bssul.service.kugou.com (BSS)",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "comment_image_upload 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 是待上传的评论图片字节。
type Query struct{ Image []byte }

// UploadResult 是上传成功后的图片 URL。
type UploadResult struct {
	URL string `json:"url"`
}

// Execute 始终返回 KindUnsupported：BSS 上传传输未接入（不伪造、不加依赖）。
func Execute(_ context.Context, _ api.Client, _ apiutil.Identity, _ Query) (*UploadResult, error) {
	return nil, apierr.New(apierr.KindUnsupported, "评论图片上传暂不支持：外部 BSS 传输未接入")
}
