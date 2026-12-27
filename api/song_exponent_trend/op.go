// Package song_exponent_trend 实现歌曲指数趋势端点（上游 module/song_exponent_trend.rs）。
package song_exponent_trend

import (
	"context"
	"sort"
	"strconv"

	"probe/api"
	"probe/api/detail"
	"probe/api/song_exponent"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSongExponentTrend, SnakeName: "song_exponent_trend",
		Upstream: "module/song_exponent_trend.rs", OriginHint: "gateway.kugou.com (web)",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_exponent_trend 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct {
	MixSongID uint64
	Days      uint16
}

type Trend struct {
	Points []Point `json:"points"`
	Count  *uint64 `json:"count"`
}

type Point struct {
	Timestamp int64   `json:"timestamp"`
	Index     float64 `json:"index"`
}

// Convert 对齐 song_exponent_trend.rs:10-42：按天（东八区）分桶、去重取最后一条，
// 过滤非法时间/负指数/非有限值，最多保留 366 天。
func Convert(raw []byte) (*Trend, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	m := detail.Obj(d)
	byDay := map[int64]Point{}
	for _, row := range detail.Rows(m["lists"]) {
		rm := detail.Obj(row)
		ts, ok := jsonutil.Unsigned(rm["date"])
		if !ok {
			continue
		}
		val, ok := f64(rm["exponent"])
		if !ok {
			continue
		}
		t := int64(ts)
		if t >= 1_000_000_000_000 {
			t /= 1000
		}
		if t < 1 || t > 253_402_300_799 || val < 0 {
			continue
		}
		byDay[(t+28800)/86400] = Point{Timestamp: t, Index: val}
	}
	days := make([]int64, 0, len(byDay))
	for k := range byDay {
		days = append(days, k)
	}
	sort.Slice(days, func(i, j int) bool { return days[i] < days[j] })
	if len(days) > 366 {
		days = days[len(days)-366:]
	}
	points := make([]Point, 0, len(days))
	for _, k := range days {
		points = append(points, byDay[k])
	}
	return &Trend{Points: points, Count: detail.Number(m["count"])}, nil
}

func f64(v any) (float64, bool) {
	if f, ok := jsonutil.Float(v); ok {
		return f, true
	}
	if s := detail.Text(v); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

// Execute 对齐 song_exponent_trend.rs:44-66：只有 30/90/366 天。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*Trend, error) {
	if q.Days != 30 && q.Days != 90 && q.Days != 366 {
		return nil, apierr.New(apierr.KindInput, "歌曲指数周期无效")
	}
	params := song_exponent.WebParams(id)
	params["mixsongid"] = strconv.FormatUint(q.MixSongID, 10)
	params["lastday"] = strconv.FormatUint(uint64(q.Days), 10)
	raw, err := detail.Read(ctx, client, id, apiutil.OriginWebGateway, "/count/v1/audio/exponent", params, nil)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
