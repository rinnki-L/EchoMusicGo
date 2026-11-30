// Package playlist_tracks_sort 对应上游 crates/echo-api/src/module/playlist_tracks_sort.rs：
// 加密云协议排序。返回的 fileid/sort 对与请求顺序独立保留；
// 实际展示顺序由后续读取同步（playlist_tracks_sort.rs:1-2）。
package playlist_tracks_sort

import (
	"context"

	"probe/api"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistTracksSort,
		SnakeName:  "playlist_tracks_sort",
		Upstream:   "module/playlist_tracks_sort.rs",
		OriginHint: "cloudlist.service.kugou.com /v1/modify_song_sort",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_tracks_sort 查询类型不匹配")
			}
			// api.Client 只暴露 RequestEndpoint；云传输需要 RequestCloud。
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "playlist_tracks_sort 缺少云传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Position 对齐 playlist_tracks_sort.rs:13-18。
type Position struct {
	FileID   uint64
	Position uint32
}

// Query 对齐 playlist_tracks_sort.rs:19-25。
type Query struct {
	CloudListID uint64
	Revision    uint64
	Positions   []Position
}

// Client 需要加密云传输（apiutil.Client 天然满足）。
type Client interface {
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// encrypted 是测试缝：生产走 cloudlist.Encrypted。
var encrypted = cloudlist.Encrypted

// buildBody 对齐 playlist_tracks_sort.rs:99-104。
func buildBody(q Query) map[string]any {
	data := make([]map[string]any, 0, len(q.Positions))
	for _, p := range q.Positions {
		data = append(data, map[string]any{"fileid": p.FileID, "sort": p.Position})
	}
	return map[string]any{
		"listid":   q.CloudListID,
		"list_ver": q.Revision,
		"type":     0,
		"data":     data,
	}
}

// Execute 对齐 playlist_tracks_sort.rs:91-107：账号/ID/排序校验 → 加密请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.CloudTrackChange, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := cloudlist.ValidID(q.CloudListID); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := validate(q); apiErr != nil {
		return nil, apiErr
	}
	plain, apiErr := encrypted(ctx, client, id, "/v1/modify_song_sort", buildBody(q))
	if apiErr != nil {
		return nil, apiErr
	}
	change, apiErr := Convert(plain)
	if apiErr != nil {
		return nil, apiErr
	}
	return change, nil
}

// validate 对齐 playlist_tracks_sort.rs:76-90：列表可跨页，故无页大小上限；
// 只拒绝空输入、重复 file ID 与重复位置。
func validate(q Query) *apierr.ApiError {
	if len(q.Positions) == 0 {
		return apierr.New(apierr.KindInput, "排序数量无效")
	}
	ids := make(map[uint64]struct{}, len(q.Positions))
	positions := make(map[uint32]struct{}, len(q.Positions))
	for _, p := range q.Positions {
		if apiErr := cloudlist.ValidID(p.FileID); apiErr != nil {
			return apiErr
		}
		if _, dup := ids[p.FileID]; dup {
			return apierr.New(apierr.KindInput, "排序 ID 或位置重复")
		}
		if _, dup := positions[p.Position]; dup {
			return apierr.New(apierr.KindInput, "排序 ID 或位置重复")
		}
		ids[p.FileID] = struct{}{}
		positions[p.Position] = struct{}{}
	}
	return nil
}
