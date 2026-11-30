// Package album_songs 实现专辑曲目端点（上游 module/album_songs.rs）。
package album_songs

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpAlbumSongs, SnakeName: "album_songs",
		Upstream: "module/album_songs.rs", OriginHint: "openapi.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "album_songs 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 album_songs.rs:172-186（page=1、page_size=30 为缺省值）。
type Query struct {
	ID       uint64
	Page     uint32
	PageSize uint32
}

const (
	firstPage       uint32 = 1
	defaultPageSize uint32 = 30
)

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// requestBody 对齐 album_songs.rs:335-341。
type requestBody struct {
	AlbumID  string `json:"album_id"`
	IsBuy    string `json:"is_buy"`
	Page     uint32 `json:"page"`
	PageSize uint32 `json:"pagesize"`
}

// buildBody 是纯函数，便于断言固定请求体。
func buildBody(id uint64, page, pageSize uint32) ([]byte, error) {
	body, err := json.Marshal(requestBody{
		AlbumID:  strconv.FormatUint(id, 10),
		IsBuy:    "",
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 album_songs.rs:342-371：POST /v1/album_audio/lite，
// router=openapi.kugou.com，kg-tid:255。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*AlbumTracks, error) {
	if q.Page == 0 {
		q.Page = firstPage
	}
	if q.PageSize == 0 {
		q.PageSize = defaultPageSize
	}
	if q.ID == 0 {
		return nil, apierr.New(apierr.KindInput, "专辑分页参数无效")
	}
	if err := apivalidate.Page(q.Page, q.PageSize, 1, 100); err != nil {
		return nil, err
	}
	body, err := buildBody(q.ID, q.Page, q.PageSize)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/album_audio/lite",
		Router: "openapi.kugou.com",
		Method: http.MethodPost,
		Body:   body,
		Headers: map[string]string{
			"kg-tid": "255",
		},
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw, q.Page, q.PageSize)
}
