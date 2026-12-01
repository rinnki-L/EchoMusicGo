// Package user_update_avatar 对应上游 crates/echo-api/src/module/user_update_avatar.rs：
// 提交一个已上传的头像文件引用（POST /v1/update_userinfo，data={"photo": file}）。
// 它只更新账号头像，不做上传/图片处理；上传属于 user_avatar_upload。
// error_code==34236 表示「已提交待审核」——是确认而非失败。
package user_update_avatar

import (
	"context"

	"probe/api"
	"probe/api/user_update"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserUpdateAvatar,
		SnakeName:  "user_update_avatar",
		Upstream:   "module/user_update_avatar.rs",
		OriginHint: "gateway.kugou.com /v1/update_userinfo（x-router: update.user.kugou.com）",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_update_avatar 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_update_avatar 缺少模式化传输能力")
			}
			dto, apiErr := Execute(ctx, client, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 user_update_avatar.rs:12-16（上游 deny_unknown_fields）。
type Query struct {
	FileName string
}

// Client 与 user_update 共用 request_grade 式传输。
type Client = user_update.Client

// Execute 对齐 user_update_avatar.rs:47-72：
// 头像引用校验 → 共享账号写协议 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*AvatarUpdate, *apierr.ApiError) {
	if !validFileReference(q.FileName) {
		return nil, apierr.New(apierr.KindInput, "头像文件引用无效")
	}
	file := q.FileName
	updated, apiErr := user_update.SubmitFields(ctx, client, id, map[string]string{"photo": file})
	if apiErr != nil {
		return nil, apiErr
	}
	return Convert(updated, file)
}

// validFileReference 对齐 user_update_avatar.rs:48-56：1..=256 字节，
// 只允许 ASCII 字母数字与 `_ . -`（拒绝路径分隔符/查询串/空白）。
func validFileReference(file string) bool {
	if file == "" || len(file) > 256 {
		return false
	}
	for i := 0; i < len(file); i++ {
		c := file[i]
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c == '_' || c == '.' || c == '-' {
			continue
		}
		return false
	}
	return true
}
