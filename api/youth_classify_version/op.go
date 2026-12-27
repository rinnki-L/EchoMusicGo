// Package youth_classify_version 实现概念收藏分类版本端点（上游 module/youth_classify_version.rs）。
package youth_classify_version

import (
	"context"
	"encoding/json"
	"time"

	"probe/api"
	"probe/api/youth"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpYouthClassifyVersion, SnakeName: "youth_classify_version",
		Upstream: "module/youth_classify_version.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "youth_classify_version 查询类型不匹配")
			}
			ec, ok := c.(api.ExtendedClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "智能分类需要 discovery 传输")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

type Query struct{ Version uint64 }

type Card struct {
	Type              *uint64         `json:"type"`
	Name              json.RawMessage `json:"name"`
	ArtistID          *string         `json:"artist_id"`
	Count             *uint64         `json:"count"`
	Minimum           *uint64         `json:"minimum"`
	Version           *uint64         `json:"version"`
	FirstID           *string         `json:"first_id"`
	FirstScid         *string         `json:"first_scid"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

type Group struct {
	Title json.RawMessage `json:"title"`
	Types json.RawMessage `json:"types"`
	Limit *uint64         `json:"limit"`
}

type Classification struct {
	Cards       []Card  `json:"cards"`
	Groups      []Group `json:"groups"`
	Version     *uint64 `json:"version"`
	SyncSeconds *uint64 `json:"sync_seconds"`
	Visible     *bool   `json:"visible"`
	Minimum     *uint64 `json:"minimum"`
}

// Convert 对齐 youth_classify_version.rs:23-58。
func Convert(raw []byte) (*Classification, error) {
	v, err := youth.ErrcodeData(raw)
	if err != nil {
		return nil, err
	}
	m := youth.Obj(v)
	out := &Classification{
		Version:     youth.Number(m["total_ver"]),
		SyncSeconds: youth.Number(m["next_sync_time"]),
		Minimum:     youth.Number(m["min_card_count"]),
	}
	if vis := youth.Number(m["is_show_catagory"]); vis != nil {
		b := *vis != 0
		out.Visible = &b
	}
	if list, ok := m["list"].([]any); ok {
		out.Cards = make([]Card, 0, len(list))
		for _, c := range list {
			cm := youth.Obj(c)
			first := youth.Obj(cm["first_song"])
			out.Cards = append(out.Cards, Card{
				Type: youth.Number(cm["cid"]), Name: rawVal(cm["name"]), ArtistID: youth.ID(cm["sid"]),
				Count: youth.Number(cm["count"]), Minimum: youth.Number(youth.Obj(cm["condition"])["count"]),
				Version: youth.Number(cm["list_ver"]), FirstID: youth.ID(first["mixsongid"]),
				FirstScid: youth.ID(first["scid"]), ProviderExtension: rawVal(cm["m2"]),
			})
		}
	}
	if list2, ok := m["list2"].([]any); ok {
		out.Groups = make([]Group, 0, len(list2))
		for _, g := range list2 {
			gm := youth.Obj(g)
			out.Groups = append(out.Groups, Group{
				Title: rawVal(gm["name"]), Types: rawVal(gm["cids"]), Limit: youth.Number(gm["max_card_count"]),
			})
		}
	}
	return out, nil
}

func rawVal(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}

// Execute 对齐 youth_classify_version.rs:59-76：POST get_version（hash 1cd1f27）。
func Execute(ctx context.Context, client youth.DiscoveryClient, id apiutil.Identity, q Query) (*Classification, error) {
	body, _ := json.Marshal(map[string]any{"userid": id.UserID, "token": id.Token, "total_ver": q.Version})
	raw, err := youth.Post(ctx, client, id, "get_version", "1cd1f27", body, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
