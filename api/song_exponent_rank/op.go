// Package song_exponent_rank 实现歌曲上榜记录端点（上游 module/song_exponent_rank.rs）。
package song_exponent_rank

import (
	"context"
	"encoding/json"
	"strconv"

	"probe/api"
	"probe/api/detail"
	"probe/api/song_exponent"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSongExponentRank, SnakeName: "song_exponent_rank",
		Upstream: "module/song_exponent_rank.rs", OriginHint: "gateway.kugou.com (web)",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_exponent_rank 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ AlbumAudioID uint64 }

type RankCharts struct {
	Charts  []Chart         `json:"charts"`
	Custom  json.RawMessage `json:"custom"`
	Updated json.RawMessage `json:"updated"`
}

type Chart struct {
	ID          *uint64         `json:"id"`
	Name        json.RawMessage `json:"name"`
	Best        *uint64         `json:"best"`
	Appearances *uint64         `json:"appearances"`
	History     []HistoryEntry  `json:"history"`
}

type HistoryEntry struct {
	Date     json.RawMessage `json:"date"`
	Position *uint64         `json:"position"`
	ID       json.RawMessage `json:"id"`
}

// Convert 对齐 song_exponent_rank.rs:9-34。
func Convert(raw []byte) (*RankCharts, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	m := detail.Obj(d)
	charts := make([]Chart, 0)
	for _, v := range detail.Rows(m["normal_list"]) {
		c := detail.Obj(v)
		history := make([]HistoryEntry, 0)
		for _, h := range detail.Rows(c["rank_sort_list"]) {
			hm := detail.Obj(h)
			history = append(history, HistoryEntry{
				Date: detail.Raw(hm["publish_date"]), Position: detail.Number(hm["sort"]), ID: detail.Raw(hm["cid"]),
			})
		}
		charts = append(charts, Chart{
			ID: detail.Number(c["rank_id"]), Name: detail.Raw(c["rank_name"]),
			Best: detail.Number(c["highest_rank"]), Appearances: detail.Number(c["rank_times"]),
			History: history,
		})
	}
	return &RankCharts{Charts: charts, Custom: detail.Raw(m["custom_list"]), Updated: detail.Raw(m["timestamp"])}, nil
}

// Execute 对齐 song_exponent_rank.rs:36-58：POST /ocean/v6/song/rank_data（web 网关）。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*RankCharts, error) {
	params := song_exponent.WebParams(id)
	params["album_audio_id"] = strconv.FormatUint(q.AlbumAudioID, 10)
	params["is_get_all"] = "1"
	body, _ := json.Marshal(map[string]string{"stats_keys": "song_kg_rank_cn_style"})
	raw, err := detail.Read(ctx, client, id, apiutil.OriginWebGateway, "/ocean/v6/song/rank_data", params, body)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
