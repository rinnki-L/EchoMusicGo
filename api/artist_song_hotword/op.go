// Package artist_song_hotword 实现歌手热词找歌的热词频次端点（上游 module/artist_song_hotword.rs）。
package artist_song_hotword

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
		Op: api.OpArtistSongHotword, SnakeName: "artist_song_hotword",
		Upstream: "module/artist_song_hotword.rs", OriginHint: "miniyueku.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_song_hotword 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ ArtistID uint64 }

type Word struct {
	Word      json.RawMessage `json:"word"`
	Frequency *uint64         `json:"frequency"`
}

type HotWords struct {
	Words             []Word          `json:"words"`
	SourceCount       *uint64         `json:"source_count"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

// Convert 对齐 artist_song_hotword.rs:11-25。
func Convert(raw []byte) (*HotWords, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	m := detail.Obj(d)
	words := make([]Word, 0)
	for _, v := range detail.Rows(m["list"]) {
		vm := detail.Obj(v)
		words = append(words, Word{Word: detail.Raw(vm["word"]), Frequency: detail.Number(vm["freq"])})
	}
	return &HotWords{
		Words: words, SourceCount: detail.Number(detail.Obj(m["singer"])["source_cnt"]),
		ProviderExtension: detail.Raw(d),
	}, nil
}

// Execute 对齐 artist_song_hotword.rs:27-41：POST /v1/singer/word_freq（MiniYueku，空 body）。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*HotWords, error) {
	raw, err := detail.Read(ctx, client, id, apiutil.OriginMiniYueku, "/v1/singer/word_freq", map[string]string{
		"singer_id": strconv.FormatUint(q.ArtistID, 10),
	}, []byte{})
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
