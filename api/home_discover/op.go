// Package home_discover 实现首页歌曲推荐端点（上游 module/home_discover.rs）。
package home_discover

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpHomeDiscover, SnakeName: "home_discover",
		Upstream: "module/home_discover.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "home_discover 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 home_discover.rs:31-39（page_size 默认 4）。
type Query struct {
	PageSize uint32
}

const defaultPageSize uint32 = 4

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 是纯函数，保持上游 json! 宏的键序（serde_json 默认 BTreeMap）。
func buildBody(id apiutil.Identity, pageSize uint32) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"support":        "only_song",
		"userid":         id.UserID,
		"recall_type":    "song",
		"today_play_num": 0,
		"pagesize":       pageSize,
		"go_ky_extra": []map[string]string{
			{"key": "network", "val": "2"},
			{"key": "play_mode", "val": "2"},
			{"key": "no_mv_ret", "val": "1"},
		},
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 home_discover.rs:298-342。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*DiscoverRecommendations, error) {
	pageSize := q.PageSize
	if pageSize == 0 {
		pageSize = defaultPageSize
	}
	body, err := buildBody(id, pageSize)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/homediscoverrec/v1/client/home_discover_rec",
		Method: http.MethodPost,
		Params: map[string]string{
			"module_key": "home_discover_rec",
			"module_id":  "1",
			"area_code":  "1",
			"platform":   "android",
			"userid":     strconv.FormatUint(id.UserID, 10),
			"clientver":  "20809",
		},
		Body: body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
