// Package artist_memory 实现歌手「听歌足迹」端点（上游 module/artist_memory.rs）。
package artist_memory

import (
	"context"
	"encoding/json"
	"strconv"

	"probe/api"
	"probe/api/detail"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpArtistMemory, SnakeName: "artist_memory",
		Upstream: "module/artist_memory.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_memory 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ ArtistID uint64 }

type TrackMetadata struct {
	ArtistListened    *bool           `json:"artist_listened"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

type Track struct {
	ID       string          `json:"id"`
	Title    json.RawMessage `json:"title"`
	Hash     json.RawMessage `json:"hash"`
	Metadata TrackMetadata   `json:"metadata"`
}

type Stats struct {
	Plays       *uint64         `json:"plays"`
	Duration    *uint64         `json:"duration"`
	Percent     json.RawMessage `json:"percent"`
	FollowDays  *uint64         `json:"follow_days"`
	Total       *uint64         `json:"total"`
	Fans        *uint64         `json:"fans"`
	FirstListen json.RawMessage `json:"first_listen"`
	FollowedAt  json.RawMessage `json:"followed_at"`
}

type Memory struct {
	Items             []Track         `json:"items"`
	Stats             Stats           `json:"stats"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

// Tracks 对齐 artist_memory.rs:11-25：把 listened_song_infos 逐条转成 Track。
func Tracks(list any) []Track {
	out := make([]Track, 0)
	for _, v := range detail.Rows(list) {
		m := detail.Obj(v)
		var listened *bool
		if b, ok := jsonutil.Bool(m["listened"]); ok {
			listened = &b
		}
		out = append(out, Track{
			ID: detail.Text(m["mixsongid"]), Title: detail.Raw(m["name"]), Hash: detail.Raw(m["hash"]),
			Metadata: TrackMetadata{ArtistListened: listened, ProviderExtension: detail.Raw(m)},
		})
	}
	return out
}

// Convert 对齐 artist_memory.rs:27-44。
func Convert(raw []byte) (*Memory, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	m := detail.Obj(d)
	items := Tracks(m["listened_song_infos"])
	milestone := detail.Obj(m["milestone"])
	return &Memory{
		Items: items,
		Stats: Stats{
			Plays: detail.Number(m["listen_total"]), Duration: detail.Number(m["listen_duration"]),
			Percent: detail.Raw(m["listen_percent"]), FollowDays: detail.Number(m["follow_day"]),
			Total: detail.Number(m["song_total"]), Fans: detail.Number(m["fans_num"]),
			FirstListen: detail.Raw(milestone["first_listen_ts"]), FollowedAt: detail.Raw(milestone["follow_ts"]),
		},
		ProviderExtension: detail.Raw(d),
	}, nil
}

// Execute 对齐 artist_memory.rs:46-71：GET /lstatistics2/v1/singer_memory，page_size=50。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*Memory, error) {
	params := map[string]string{"singer_id": strconv.FormatUint(q.ArtistID, 10), "page_size": "50"}
	raw, err := detail.Read(ctx, client, id, apiutil.OriginGateway, "/lstatistics2/v1/singer_memory", params, nil)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
