// Package youth_audio_extend 实现歌曲扩展信息端点（上游 module/youth_audio_extend.rs）。
package youth_audio_extend

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/youth"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpYouthAudioExtend, SnakeName: "youth_audio_extend",
		Upstream: "module/youth_audio_extend.rs", OriginHint: "openapicdn.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "youth_audio_extend 查询类型不匹配")
			}
			ec, ok := c.(api.ExtendedClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "智能分类需要 discovery 传输")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

type Query struct{ IDs []uint64 }

type Artist struct {
	ID   *string         `json:"id"`
	Name json.RawMessage `json:"name"`
}

type ExtendItem struct {
	ID                *string         `json:"id"`
	Published         *uint64         `json:"published"`
	Language          json.RawMessage `json:"language"`
	Year              *uint32         `json:"year"`
	Genre             *string         `json:"genre"`
	Attributes        *string         `json:"attributes"`
	Bpm               *uint64         `json:"bpm"`
	Artists           []Artist        `json:"artists"`
	Status            *uint64         `json:"status"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

type Extend struct {
	Items []ExtendItem `json:"items"`
}

// query 对齐 youth_audio_extend.rs:16-30：固定百分号编码的 JSON 数组。
func query(ids []uint64) string {
	rows := make([]string, 0, len(ids))
	for _, n := range ids {
		rows = append(rows, fmt.Sprintf("%%7B%%22entity_id%%22%%3A%%22%d%%22%%7D", n))
	}
	return youth.SignedQuery([][2]string{
		{"data", "%5B" + strings.Join(rows, "%2C") + "%5D"},
		{"fields", "base,tagmap,extra,ipmap,authors.base"},
		{"source", "6"},
		{"show_privilege", "1"},
	})
}

func songFacts(row any) ExtendItem {
	m := youth.Obj(row)
	base := youth.Obj(m["base"])
	authors := make([]Artist, 0)
	for _, a := range youth.Arr(m["authors"]) {
		am := youth.Obj(youth.Obj(a)["base"])
		authors = append(authors, Artist{ID: youth.ID(am["author_id"]), Name: rawVal(am["author_name"])})
	}
	var year *uint32
	if date := youth.Text(base["publish_date"]); date != "" {
		if first := strings.SplitN(date, "-", 2)[0]; first != "" {
			if v, err := strconv.ParseUint(first, 10, 32); err == nil {
				y := uint32(v)
				year = &y
			}
		}
	}
	return ExtendItem{
		ID: youth.ID(base["album_audio_id"]), Published: youth.Number(base["is_publish"]),
		Language: rawVal(base["language"]), Year: year,
		Genre: youth.ID(youth.Obj(m["tagmap"])["genre0"]), Attributes: youth.ID(youth.Obj(m["ipmap"])["attr0"]),
		Bpm: youth.Number(youth.Obj(m["extra"])["bpm"]), Artists: authors, Status: youth.Number(m["__status"]),
		ProviderExtension: rawVal(row),
	}
}

// Convert 对齐 youth_audio_extend.rs:31-58。
func Convert(raw []byte) (*Extend, error) {
	d, err := youth.HistoryData(raw)
	if err != nil {
		return nil, err
	}
	if _, ok := d.([]any); !ok {
		return &Extend{}, nil
	}
	items := make([]ExtendItem, 0)
	for _, row := range youth.Arr(d) {
		items = append(items, songFacts(row))
	}
	return &Extend{Items: items}, nil
}

func rawVal(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}

// Execute 对齐 youth_audio_extend.rs:60-93。
func Execute(ctx context.Context, client youth.DiscoveryClient, id apiutil.Identity, q Query) (*Extend, error) {
	if len(q.IDs) == 0 || len(q.IDs) > 50 {
		return nil, apierr.New(apierr.KindInput, "歌曲扩展信息每次需要 1 至 50 个歌曲 ID")
	}
	for _, n := range q.IDs {
		if n == 0 {
			return nil, apierr.New(apierr.KindInput, "歌曲扩展信息每次需要 1 至 50 个歌曲 ID")
		}
	}
	path := "/v1/audio/client_bg?" + query(q.IDs)
	raw, err := youth.Send(ctx, client, id, apiutil.OriginAudioExtend, path, "multitrack_hash_completion", "588a841", map[string]string{}, nil)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
