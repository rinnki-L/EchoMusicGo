package album_audios

import (
	"context"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpAlbumAudios, SnakeName: "album_audios",
		Upstream: "module/album_audios.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "album_audios 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 album_audios.rs 的 PageQuery：id 必填，page 默认 1，page_size 默认 30。
type Query struct {
	ID       uint64
	Page     uint32
	PageSize uint32
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 album_audios.rs:85-117：GET /openapi/v1/union/album/audios，
// is_buy=0 且打开 info/tags/intro/dycover/timelength/awards 等展示开关。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*AlbumAudios, error) {
	if q.ID == 0 || q.Page == 0 || q.PageSize < 1 || q.PageSize > 100 {
		return nil, apierr.New(apierr.KindInput, "专辑分页参数无效")
	}
	params := map[string]string{
		"album_id": strconv.FormatUint(q.ID, 10),
		"page":     strconv.FormatUint(uint64(q.Page), 10),
		"pagesize": strconv.FormatUint(uint64(q.PageSize), 10),
		"is_buy":   "0",
	}
	for _, key := range []string{
		"area_code", "show_album_info", "show_album_tags", "show_short_intro_v2",
		"show_dycover", "show_classical_author", "show_album_audios_timelength", "show_awards",
	} {
		params[key] = "1"
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/openapi/v1/union/album/audios",
		Method: http.MethodGet, Params: params,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw, q.Page, q.PageSize)
}
