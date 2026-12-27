// Package song_exponent 实现歌曲音乐指数端点（上游 module/song_exponent.rs）。
package song_exponent

import (
	"context"
	"encoding/json"
	"strconv"

	"probe/api"
	"probe/api/detail"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSongExponent, SnakeName: "song_exponent",
		Upstream: "module/song_exponent.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_exponent 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ MixSongID uint64 }

// Exponent 对齐 song_exponent.rs:12-24。
type Exponent struct {
	ID                string          `json:"id"`
	Date              json.RawMessage `json:"date"`
	Rank              *uint64         `json:"rank"`
	RankChange        json.RawMessage `json:"rank_change"`
	Index             json.RawMessage `json:"index"`
	IndexChange       string          `json:"index_change"`
	Listeners         *uint64         `json:"listeners"`
	NewListeners      json.RawMessage `json:"new_listeners"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

// WebParams 对齐 song_exponent.rs:46-52：登录时带 user_id。供 rank/trend 复用。
func WebParams(id apiutil.Identity) map[string]string {
	params := map[string]string{}
	if id.UserID != 0 {
		params["user_id"] = strconv.FormatUint(id.UserID, 10)
	}
	return params
}

// Convert 对齐 song_exponent.rs:8-20。
func Convert(raw []byte) (*Exponent, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	m := detail.Obj(d)
	return &Exponent{
		ID:                detail.Text(m["mixsongid"]),
		Date:              detail.Raw(m["date"]),
		Rank:              detail.Number(m["rank"]),
		RankChange:        detail.Raw(m["rank_diff"]),
		Index:             detail.Raw(m["exponent"]),
		IndexChange:       detail.Text(m["exponent_diff"]),
		Listeners:         detail.Number(m["listener_num"]),
		NewListeners:      detail.Raw(m["listener_num_incr"]),
		ProviderExtension: detail.Raw(d),
	}, nil
}

// Execute 对齐 song_exponent.rs:27-44：GET /count/v1/rank_audio/exponent，scid=0。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*Exponent, error) {
	raw, err := detail.Read(ctx, client, id, apiutil.OriginGateway, "/count/v1/rank_audio/exponent", map[string]string{
		"mixsongid": strconv.FormatUint(q.MixSongID, 10), "scid": "0",
	}, nil)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
