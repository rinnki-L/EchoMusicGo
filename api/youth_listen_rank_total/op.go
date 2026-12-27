// Package youth_listen_rank_total 对应上游 module/youth_listen_rank_total.rs：
// 累计听歌数与一张封面。走同一概念排行 host（kind=1）。
package youth_listen_rank_total

import (
	"context"

	"probe/api"
	"probe/api/youthkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpYouthListenRankTotal,
		SnakeName:  "youth_listen_rank_total",
		Upstream:   "module/youth_listen_rank_total.rs",
		OriginHint: "listenservice.kugou.com /v3/get_listen_total",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			client, ok := c.(youthkit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "youth_listen_rank_total 缺少概念请求传输能力")
			}
			return Execute(ctx, client, id)
		},
	})
}

// Query 无入参。
type Query struct{}

// Total 对齐 youth_listen_rank_total.rs:10-18。
type Total struct {
	ListenTotal *uint64 `json:"listen_total"`
	Cover       string  `json:"cover"`
}

// Execute 对齐 youth_listen_rank_total.rs:19-25。
func Execute(ctx context.Context, client youthkit.Client, id apiutil.Identity) (*Total, error) {
	raw, apiErr := youthkit.Rank(ctx, client, id, 1, "/v3/get_listen_total")
	if apiErr != nil {
		return nil, apiErr
	}
	total, cerr := Convert(raw)
	if cerr != nil {
		return nil, cerr
	}
	return total, nil
}

// Convert 对齐 youth_listen_rank_total.rs:19-21。
func Convert(raw []byte) (*Total, *apierr.ApiError) {
	data, apiErr := youthkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	m, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	return &Total{
		ListenTotal: youthkit.Number(m["listen_total"]),
		Cover:       youthkit.Text(m["cover"]),
	}, nil
}
