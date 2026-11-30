// Package search_suggest 实现搜索建议端点（上游 module/search_suggest.rs）。
package search_suggest

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpSearchSuggest,
		SnakeName:  "search_suggest",
		Upstream:   "module/search_suggest.rs",
		OriginHint: "searchtip.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "search_suggest 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 search_suggest.rs:93-104。
type Query struct {
	Keyword         string
	AlbumLimit      uint32
	CorrectionLimit uint32
	MvLimit         uint32
	MusicLimit      uint32
}

// Client 是 RequestEndpoint 最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 search_suggest.rs:141-165：校验 keyword 与 4 个 limit∈[1,100]。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Suggestions, error) {
	if q.AlbumLimit == 0 {
		q.AlbumLimit = 10
	}
	if q.CorrectionLimit == 0 {
		q.CorrectionLimit = 10
	}
	if q.MvLimit == 0 {
		q.MvLimit = 10
	}
	if q.MusicLimit == 0 {
		q.MusicLimit = 10
	}
	if strings.TrimSpace(q.Keyword) == "" ||
		!inRange(q.AlbumLimit) || !inRange(q.CorrectionLimit) || !inRange(q.MvLimit) || !inRange(q.MusicLimit) {
		return nil, apierr.New(apierr.KindInput, "搜索建议参数无效")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/getSearchTip",
		Router: "searchtip.kugou.com",
		Method: http.MethodGet,
		Params: map[string]string{
			"keyword":         q.Keyword,
			"AlbumTipCount":   strconv.FormatUint(uint64(q.AlbumLimit), 10),
			"CorrectTipCount": strconv.FormatUint(uint64(q.CorrectionLimit), 10),
			"MVTipCount":      strconv.FormatUint(uint64(q.MvLimit), 10),
			"MusicTipCount":   strconv.FormatUint(uint64(q.MusicLimit), 10),
			"radiotip":        "1",
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

func inRange(n uint32) bool { return n >= 1 && n <= 100 }
