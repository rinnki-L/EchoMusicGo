// Package youth_audio_cover 实现歌曲收藏封面兜底端点（上游 module/youth_audio_cover.rs）。
package youth_audio_cover

import (
	"context"
	"encoding/json"
	"strconv"

	"probe/api"
	"probe/api/youth"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpYouthAudioCover, SnakeName: "youth_audio_cover",
		Upstream: "module/youth_audio_cover.rs", OriginHint: "expendablekmrcdn.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "youth_audio_cover 查询类型不匹配")
			}
			ec, ok := c.(api.ExtendedClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "智能分类需要 discovery 传输")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

type Query struct{ ID uint64 }

type Cover struct {
	CoverURL          *string         `json:"cover_url"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

// Convert 对齐 youth_audio_cover.rs:15-32：优先 album.cover，其次首个非空作者头像。
func Convert(raw []byte) (*Cover, error) {
	d, err := youth.HistoryData(raw)
	if err != nil {
		return nil, err
	}
	m := youth.Obj(d)
	var url *string
	if c := youth.Text(youth.Obj(m["album"])["cover"]); c != "" {
		url = &c
	} else {
		for _, a := range youth.Arr(m["authors"]) {
			if av := youth.Text(youth.Obj(a)["avatar"]); av != "" {
				url = &av
				break
			}
		}
	}
	prov, _ := json.Marshal(d)
	return &Cover{CoverURL: url, ProviderExtension: prov}, nil
}

// Execute 对齐 youth_audio_cover.rs:34-47：GET /v3/album_audio/cover（Climax）。
func Execute(ctx context.Context, client youth.DiscoveryClient, id apiutil.Identity, q Query) (*Cover, error) {
	query := youth.SignedQuery([][2]string{{"album_audio_id", strconv.FormatUint(q.ID, 10)}, {"isCdn", "1"}})
	path := "/v3/album_audio/cover?" + query
	raw, err := youth.Send(ctx, client, id, apiutil.OriginClimax, path, "album_audio_cover", "20afee4", map[string]string{}, nil)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
