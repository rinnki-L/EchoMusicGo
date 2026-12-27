// Package artist_memory_listened 实现歌手「听过的歌」分页（上游 module/artist_memory_listened.rs）。
package artist_memory_listened

import (
	"context"
	"strconv"

	"probe/api"
	"probe/api/artist_memory"
	"probe/api/detail"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpArtistMemoryListened, SnakeName: "artist_memory_listened",
		Upstream: "module/artist_memory_listened.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_memory_listened 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct {
	ArtistID uint64
	Page     uint32
	PageSize uint32
}

type Listened struct {
	Items []artist_memory.Track `json:"items"`
}

// Convert 对齐 artist_memory_listened.rs:9-12。
func Convert(raw []byte) (*Listened, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	return &Listened{Items: artist_memory.Tracks(d)}, nil
}

// Execute 对齐 artist_memory_listened.rs:14-36：GET /lstatistics2/v1/singer_memory/listened。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*Listened, error) {
	if q.ArtistID == 0 || q.Page == 0 || q.PageSize < 1 || q.PageSize > 100 {
		return nil, apierr.New(apierr.KindInput, "分页参数无效")
	}
	params := map[string]string{
		"singer_id": strconv.FormatUint(q.ArtistID, 10),
		"page":      strconv.FormatUint(uint64(q.Page), 10),
		"page_size": strconv.FormatUint(uint64(q.PageSize), 10),
	}
	raw, err := detail.Read(ctx, client, id, apiutil.OriginGateway, "/lstatistics2/v1/singer_memory/listened", params, nil)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
