// Package playlist_sort 实现歌单库顺序端点（上游 module/playlist_sort.rs）：
// 加密云协议；owned/collected 两类歌单的 position 独立排序。
package playlist_sort

import (
	"context"

	"probe/api"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistSort,
		SnakeName:  "playlist_sort",
		Upstream:   "module/playlist_sort.rs",
		OriginHint: "cloudlist.service.kugou.com /v1/modify_list_sort",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_sort 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "playlist_sort 缺少云传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Kind 对齐 playlist_sort.rs:13-26：owned=0，collected=1。
type Kind uint32

const (
	KindOwned     Kind = 0
	KindCollected Kind = 1
)

func (k Kind) wire() uint32 { return uint32(k) }

// Position 对齐 playlist_sort.rs:27-33。
type Position struct {
	CloudListID uint64
	Kind        Kind
	Position    uint32
}

// Query 对齐 playlist_sort.rs:34-39。
type Query struct {
	TotalRevision uint64
	Positions     []Position
}

// Client 需要加密云传输（apiutil.Client 天然满足）。
type Client interface {
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// encrypted 是测试缝：生产走 cloudlist.Encrypted。
var encrypted = cloudlist.Encrypted

// buildBody 对齐 playlist_sort.rs:125-131。
func buildBody(q Query) map[string]any {
	data := make([]map[string]any, 0, len(q.Positions))
	for _, p := range q.Positions {
		data = append(data, map[string]any{"listid": p.CloudListID, "type": p.Kind.wire(), "sort": p.Position})
	}
	return map[string]any{"total_ver": q.TotalRevision, "data": data}
}

// Execute 对齐 playlist_sort.rs:118-134：账号 → 校验 → 加密请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*LibraryOrderChange, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := validate(q); apiErr != nil {
		return nil, apiErr
	}
	plain, apiErr := encrypted(ctx, client, id, "/v1/modify_list_sort", buildBody(q))
	if apiErr != nil {
		return nil, apiErr
	}
	change, apiErr := Convert(plain)
	if apiErr != nil {
		return nil, apiErr
	}
	return change, nil
}

// validate 对齐 playlist_sort.rs:80-93：非空、ID 有效、cloud_list_id 唯一、
// (kind, position) 组合唯一。
func validate(q Query) *apierr.ApiError {
	if len(q.Positions) == 0 {
		return apierr.New(apierr.KindInput, "歌单排序数量无效")
	}
	ids := make(map[uint64]struct{}, len(q.Positions))
	kindPos := make(map[[2]uint32]struct{}, len(q.Positions))
	for _, p := range q.Positions {
		if apiErr := cloudlist.ValidID(p.CloudListID); apiErr != nil {
			return apiErr
		}
		if _, dup := ids[p.CloudListID]; dup {
			return apierr.New(apierr.KindInput, "歌单排序 ID 或同类位置重复")
		}
		key := [2]uint32{uint32(p.Kind), p.Position}
		if _, dup := kindPos[key]; dup {
			return apierr.New(apierr.KindInput, "歌单排序 ID 或同类位置重复")
		}
		ids[p.CloudListID] = struct{}{}
		kindPos[key] = struct{}{}
	}
	return nil
}
