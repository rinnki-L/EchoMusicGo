package playlist_track_all

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistTrackAll,
		SnakeName:  "playlist_track_all",
		Upstream:   "module/playlist_track_all.rs",
		OriginHint: "gateway",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_track_all 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, c, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 playlist_track_all.rs:71-77。
type Query struct {
	GlobalID string
	Page     uint32
	PageSize uint32
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 playlist_track_all.rs:129-169：GET，不需要登录；
// begin_idx=(page-1)*page_size，params 逐字对齐上游。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.Page[PublicPlaylistTrack], *apierr.ApiError) {
	if q.Page == 0 || q.PageSize < 1 || q.PageSize > 200 ||
		q.GlobalID == "" || len(q.GlobalID) > 256 {
		return nil, apierr.New(apierr.KindInput, "公开歌单或分页参数无效")
	}
	beginIdx := uint64(q.Page-1) * uint64(q.PageSize)
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/pubsongs/v2/get_other_list_file_nofilt",
		Method: http.MethodGet,
		Params: map[string]string{
			"area_code":            "1",
			"begin_idx":            strconv.FormatUint(beginIdx, 10),
			"plat":                 "1",
			"type":                 "1",
			"mode":                 "1",
			"personal_switch":      "1",
			"extend_fields":        strings.Join([]string{"abtags", "hot_cmt", "popularization"}, ","),
			"pagesize":             strconv.FormatUint(uint64(q.PageSize), 10),
			"global_collection_id": q.GlobalID,
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, asApiError(err)
	}
	return Convert(raw, q.Page, q.PageSize)
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
