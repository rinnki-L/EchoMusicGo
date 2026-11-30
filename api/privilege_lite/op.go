// Package privilege_lite 实现歌曲权益查询端点（上游 module/privilege_lite.rs）。
package privilege_lite

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpPrivilegeLite, SnakeName: "privilege_lite",
		Upstream: "module/privilege_lite.rs", OriginHint: "media.store.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "privilege_lite 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// ResourceQuery 对齐 privilege_lite.rs:259-264。
type ResourceQuery struct {
	Hash    string
	AlbumID *uint64
}

// Query 对齐 privilege_lite.rs:265-269。
type Query struct {
	Resources []ResourceQuery
}

const maxResources = 100

// 对齐 privilege_lite.rs:338-348 的 9 档 qualities。
var qualities = []string{
	"128", "320", "flac", "high", "viper_atmos", "viper_tape",
	"viper_clear", "super", "multitrack",
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 对齐 privilege_lite.rs:317-349。
func buildBody(resources []ResourceQuery) ([]byte, error) {
	rows := make([]map[string]any, 0, len(resources))
	for _, r := range resources {
		var albumID any = 0
		if r.AlbumID != nil {
			albumID = strconv.FormatUint(*r.AlbumID, 10)
		}
		rows = append(rows, map[string]any{
			"type":     "audio",
			"page_id":  0,
			"hash":     strings.ToLower(r.Hash),
			"album_id": albumID,
		})
	}
	body, err := json.Marshal(map[string]any{
		"appid":            3116,
		"area_code":        1,
		"behavior":         "play",
		"clientver":        11440,
		"need_hash_offset": 1,
		"relate":           1,
		"support_verify":   1,
		"resource":         rows,
		"qualities":        qualities,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 privilege_lite.rs:295-362。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]ResourcePrivileges, error) {
	if len(q.Resources) == 0 || len(q.Resources) > maxResources {
		return nil, apierr.New(apierr.KindInput, "歌曲权益查询参数无效")
	}
	seen := make(map[string]struct{}, len(q.Resources))
	for _, r := range q.Resources {
		if !apivalidate.Hash32(r.Hash) {
			return nil, apierr.New(apierr.KindInput, "歌曲权益查询参数无效")
		}
		lower := strings.ToLower(r.Hash)
		if _, ok := seen[lower]; ok {
			return nil, apierr.New(apierr.KindInput, "重复的歌曲权益查询")
		}
		seen[lower] = struct{}{}
	}
	body, err := buildBody(q.Resources)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/get_res_privilege/lite",
		Router: "media.store.kugou.com",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
