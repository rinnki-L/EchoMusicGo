// Package playlist_add 对应上游 crates/echo-api/src/module/playlist_add.rs：
// 云歌单创建与 source-1/source-2 收藏。收藏 ACK 与创建共用
// LibraryPlaylistChange 信封（playlist_add.rs:1-2）。
package playlist_add

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistAdd,
		SnakeName:  "playlist_add",
		Upstream:   "module/playlist_add.rs",
		OriginHint: "gateway.kugou.com /cloudlist.service/v5/add_list",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_add 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 playlist_add.rs:12-19。
type Query struct {
	Title      string
	Private    bool
	Collection *Collection
}

// Collection 对齐 playlist_add.rs:20-27。
type Collection struct {
	Source          uint32
	CreatorID       *uint64
	CreatorListID   uint64
	CreatorGlobalID string
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 对齐 playlist_add.rs:70-81：创建/收藏共用基础字段，
// 收藏时改 type/source 并补 creator 字段。
func buildBody(id apiutil.Identity, q Query) map[string]any {
	body := map[string]any{
		"userid":          id.UserID,
		"token":           id.Token,
		"total_ver":       0,
		"name":            q.Title,
		"type":            0,
		"source":          1,
		"is_pri":          boolToUint32(q.Private),
		"list_create_gid": "",
		"from_shupinmv":   0,
	}
	if c := q.Collection; c != nil {
		body["type"] = 1
		body["is_pri"] = 0
		body["source"] = c.Source
		body["list_create_listid"] = c.CreatorListID
		body["list_create_gid"] = c.CreatorGlobalID
		if c.CreatorID != nil {
			body["list_create_userid"] = *c.CreatorID
		}
	}
	return body
}

// Execute 对齐 playlist_add.rs:63-97：账号/文本校验 → 明文写请求
// （收藏时 params 为空，否则 write_params）→ Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.LibraryPlaylistChange, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := cloudlist.Text(q.Title, 1024, false); apiErr != nil {
		return nil, apiErr
	}
	params := map[string]string{}
	if q.Collection == nil {
		params = cloudlist.WriteParams(id)
	} else if apiErr := cloudlist.ValidID(q.Collection.CreatorListID); apiErr != nil {
		return nil, apiErr
	}
	body, err := json.Marshal(buildBody(id, q))
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/cloudlist.service/v5/add_list",
		Method: http.MethodPost,
		Params: params,
		Body:   body,
	})
	if err != nil {
		return nil, asApiError(err)
	}
	change, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return change, nil
}

func boolToUint32(value bool) uint32 {
	if value {
		return 1
	}
	return 0
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
