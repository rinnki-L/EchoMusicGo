// Package youth_classify_songs 实现概念收藏分类歌曲端点（上游 module/youth_classify_songs.rs）。
package youth_classify_songs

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
		Op: api.OpYouthClassifySongs, SnakeName: "youth_classify_songs",
		Upstream: "module/youth_classify_songs.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "youth_classify_songs 查询类型不匹配")
			}
			ec, ok := c.(api.ExtendedClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "智能分类需要 discovery 传输")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

type Query struct {
	CID  uint32
	Name string
}

type Item struct {
	ID   *string `json:"id"`
	Scid *string `json:"scid"`
}

type Songs struct {
	Items    []Item          `json:"items"`
	Version  *uint64         `json:"version"`
	Name     json.RawMessage `json:"name"`
	Subtitle json.RawMessage `json:"subtitle"`
}

// Execute 对齐 youth_classify_songs.rs:55-84：分页拉 get_songs，校验 list_ver 一致、
// offset 前进，最多 199 页后报错。
func Execute(ctx context.Context, client youth.DiscoveryClient, id apiutil.Identity, q Query) (*Songs, error) {
	items := make([]Item, 0)
	var offset uint64
	var version *uint64
	for i := 0; i < 199; i++ {
		body, _ := json.Marshal(map[string]any{
			"userId": id.UserID, "token": id.Token, "cid": q.CID, "name": q.Name,
			"offset": offset, "pagesize": 100,
		})
		raw, err := youth.Post(ctx, client, id, "get_songs", "4d254e0", body, time.Now().Unix())
		if err != nil {
			return nil, err
		}
		page, err := youth.ErrcodeData(raw)
		if err != nil {
			return nil, err
		}
		pm := youth.Obj(page)
		pageVersion := youth.Number(pm["list_ver"])
		if version != nil && pageVersion != nil && *version != *pageVersion {
			return nil, apierr.New(apierr.KindBusiness, "分类歌曲已更新，请重试")
		}
		if version == nil {
			version = pageVersion
		}
		if songs, ok := pm["songs"].([]any); ok {
			for _, s := range songs {
				sm := youth.Obj(s)
				items = append(items, Item{ID: youth.ID(sm["mixsongid"]), Scid: youth.ID(sm["scid"])})
			}
		}
		if hasMore := youth.Number(pm["has_more"]); hasMore == nil || *hasMore != 1 {
			return &Songs{Items: items, Version: version, Name: rawVal(pm["name"]), Subtitle: rawVal(pm["name2"])}, nil
		}
		next := youth.Number(pm["offset"])
		if next == nil || *next <= offset {
			return nil, apierr.New(apierr.KindBusiness, "分类歌曲分页未前进，请重试")
		}
		offset = *next
	}
	return nil, apierr.New(apierr.KindBusiness, "分类歌曲超出分页上限")
}

func rawVal(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}
