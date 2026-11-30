// Package playlist_update 对应上游 crates/echo-api/src/module/playlist_update.rs：
// 账号内歌单元数据修改（含观察到的自定义封面引用）。省略 cover_reference 表示
// 保留原封面；空串/路径猜测一律拒绝（playlist_update.rs:1-2）。
package playlist_update

import (
	"context"
	"strings"

	"probe/api"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistUpdate,
		SnakeName:  "playlist_update",
		Upstream:   "module/playlist_update.rs",
		OriginHint: "cloudlist.service.kugou.com /v1/modify_list",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_update 查询类型不匹配")
			}
			// api.Client 只暴露 RequestEndpoint；云传输需要 RequestCloud。
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "playlist_update 缺少云传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 playlist_update.rs:12-24。Kind 零值按 owned（上游 serde default）。
type Query struct {
	CloudListID    uint64
	Kind           Kind
	TotalRevision  uint64
	SortIndex      int64
	Title          *string
	Description    string
	Tags           string
	CoverReference *string
}

// Client 需要加密云传输（apiutil.Client 天然满足）。
type Client interface {
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// encrypted 是测试缝：生产走 cloudlist.Encrypted（真随机 seed/系统时间），
// 用例换成 cloudlist.EncryptedAt 以固定 seed/时间。
var encrypted = cloudlist.Encrypted

// buildBody 对齐 playlist_update.rs:73-79。
func buildBody(q Query, kind uint32) map[string]any {
	body := map[string]any{
		"listid":    q.CloudListID,
		"total_ver": q.TotalRevision,
		"type":      kind,
		"sort":      q.SortIndex,
		"intro":     q.Description,
		"tags":      q.Tags,
	}
	if q.Title != nil {
		body["name"] = *q.Title
	}
	if q.CoverReference != nil {
		body["pic"] = *q.CoverReference
	}
	return body
}

// Execute 对齐 playlist_update.rs:66-83：账号/参数校验 → 加密修改 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.LibraryPlaylistChange, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	kind, apiErr := validate(q)
	if apiErr != nil {
		return nil, apiErr
	}
	plain, apiErr := encrypted(ctx, client, id, "/v1/modify_list", buildBody(q, kind))
	if apiErr != nil {
		return nil, apiErr
	}
	change, apiErr := Convert(plain)
	if apiErr != nil {
		return nil, apiErr
	}
	return change, nil
}

// validate 对齐 playlist_update.rs:84-99，返回已校验的 type 值。
func validate(q Query) (uint32, *apierr.ApiError) {
	if apiErr := cloudlist.ValidID(q.CloudListID); apiErr != nil {
		return 0, apiErr
	}
	if apiErr := cloudlist.Text(q.Description, 16384, true); apiErr != nil {
		return 0, apiErr
	}
	if apiErr := cloudlist.Text(q.Tags, 4096, true); apiErr != nil {
		return 0, apiErr
	}
	if q.Title != nil {
		if apiErr := cloudlist.Text(*q.Title, 1024, false); apiErr != nil {
			return 0, apiErr
		}
	}
	if q.CoverReference != nil {
		name, ok := strings.CutPrefix(*q.CoverReference, "custom/")
		if !ok || !validFileName(name) {
			return 0, apierr.New(apierr.KindInput, "封面引用无效")
		}
	}
	return q.Kind.Wire()
}

// validFileName 对齐 playlist_pic_upload.rs:60-68：<=255 字节、以 .png 结尾、
// 基名非空且只含 ASCII 字母数字 / _ / -。
func validFileName(name string) bool {
	if len(name) > 255 {
		return false
	}
	base, ok := strings.CutSuffix(name, ".png")
	if !ok || base == "" {
		return false
	}
	for i := 0; i < len(base); i++ {
		b := base[i]
		if (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '-' {
			continue
		}
		return false
	}
	return true
}
