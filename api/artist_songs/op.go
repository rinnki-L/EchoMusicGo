// Package artist_songs 实现歌手歌曲端点（上游 module/artist_audios_new.rs；
// 上游 operation=artist_songs，文件名是历史遗留）。
package artist_songs

import (
	"context"
	"net/http"
	"strconv"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpArtistSongs, SnakeName: "artist_songs",
		Upstream: "module/artist_audios_new.rs", OriginHint: "openapi.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_songs 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 artist_audios_new.rs:178-197（page=1、page_size=100、sort="new"）。
type Query struct {
	ID       uint64
	Page     uint32
	PageSize uint32
	Sort     string
}

const (
	firstPage       uint32 = 1
	defaultPageSize uint32 = 100
	defaultSort            = "new"
)

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 artist_audios_new.rs:343-383。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.Page[ArtistSong], error) {
	if q.Page == 0 {
		q.Page = firstPage
	}
	if q.PageSize == 0 {
		q.PageSize = defaultPageSize
	}
	if q.Sort == "" {
		q.Sort = defaultSort
	}
	if q.ID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌手歌曲分页参数无效")
	}
	if err := apivalidate.Page(q.Page, q.PageSize, 1, 100); err != nil {
		return nil, err
	}
	sort, ok := map[string]string{"hot": "1", "new": "2"}[q.Sort]
	if !ok {
		return nil, apierr.New(apierr.KindInput, "歌手歌曲排序无效")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/openapi/kmr/v2/audio_group/author",
		Method: http.MethodGet,
		Params: map[string]string{
			"author_id":           strconv.FormatUint(q.ID, 10),
			"area_code":           "all",
			"sort":                sort,
			"page":                strconv.FormatUint(uint64(q.Page), 10),
			"pagesize":            strconv.FormatUint(uint64(q.PageSize), 10),
			"replace_api_version": "1",
			"mvdata_need":         "1",
			"show_audio_honor":    "1",
			"show_audio_tag":      "1",
			"replace_need":        "1",
		},
		Headers: map[string]string{"kg-tid": "36"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw, q.Page, q.PageSize)
}
