// Package search_lyric 实现歌词候选搜索端点（上游 module/search_lyric.rs）。
package search_lyric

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
		Op:         api.OpSearchLyric,
		SnakeName:  "search_lyric",
		Upstream:   "module/search_lyric.rs",
		OriginHint: "lyrics",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "search_lyric 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 search_lyric.rs:8-21 的 untagged 二选一。
type Query struct {
	Hash          string
	SongID        uint64
	Keywords      string
	DurationMS    uint64
	AllCandidates bool
}

// Client 是 RequestEndpoint 最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 search_lyric.rs:144-160：Origin=Lyrics / GET /v1/search。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]Candidate, error) {
	params := map[string]string{
		"appid":     "3116",
		"clientver": "11440",
		"duration":  strconv.FormatUint(q.DurationMS, 10),
		"lrctxt":    "1",
		"man":       "no",
	}
	if q.AllCandidates {
		params["man"] = "yes"
	}
	if q.Hash != "" {
		params["hash"] = q.Hash
		params["album_audio_id"] = strconv.FormatUint(q.SongID, 10)
		params["keyword"] = ""
	} else {
		params["keyword"] = strings.TrimSpace(q.Keywords)
		params["hash"] = ""
		params["album_audio_id"] = "0"
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginLyrics,
		Path:   "/v1/search",
		Method: http.MethodGet,
		Params: params,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
