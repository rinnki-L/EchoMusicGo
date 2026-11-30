// Package playlist_tracks_del 对应上游 crates/echo-api/src/module/playlist_tracks_del.rs：
// 云歌单删歌。file ID 必须来自新鲜的曲目读取，不是 mixsongid/公开歌曲 ID
// （playlist_tracks_del.rs:1）。
package playlist_tracks_del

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
		Op:         api.OpPlaylistTracksDel,
		SnakeName:  "playlist_tracks_del",
		Upstream:   "module/playlist_tracks_del.rs",
		OriginHint: "cloudlist.service.kugou.com /v4/delete_songs",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_tracks_del 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 playlist_tracks_del.rs:12-17。
type Query struct {
	CloudListID uint64
	FileIDs     []uint64
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 请求体字段对齐 playlist_tracks_del.rs:63-68。
type requestBody struct {
	UserID  uint64      `json:"userid"`
	Token   string      `json:"token"`
	ListID  uint64      `json:"listid"`
	ListVer uint32      `json:"list_ver"`
	Type    uint32      `json:"type"`
	Data    []fileEntry `json:"data"`
}

type fileEntry struct {
	FileID uint64 `json:"fileid"`
}

// Execute 对齐 playlist_tracks_del.rs:46-80：账号/ID/数量/去重校验 →
// 明文写请求（params 为空）→ Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.CloudTrackChange, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := cloudlist.ValidID(q.CloudListID); apiErr != nil {
		return nil, apiErr
	}
	if len(q.FileIDs) == 0 || len(q.FileIDs) > 300 {
		return nil, apierr.New(apierr.KindInput, "删歌数量无效")
	}
	seen := make(map[uint64]struct{}, len(q.FileIDs))
	data := make([]fileEntry, 0, len(q.FileIDs))
	for _, fileID := range q.FileIDs {
		if apiErr := cloudlist.ValidID(fileID); apiErr != nil {
			return nil, apiErr
		}
		if _, dup := seen[fileID]; dup {
			return nil, apierr.New(apierr.KindInput, "文件 ID 重复")
		}
		seen[fileID] = struct{}{}
		data = append(data, fileEntry{FileID: fileID})
	}
	body, err := json.Marshal(requestBody{
		UserID:  id.UserID,
		Token:   id.Token,
		ListID:  q.CloudListID,
		ListVer: 0,
		Type:    0,
		Data:    data,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v4/delete_songs",
		Router: "cloudlist.service.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{},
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

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
