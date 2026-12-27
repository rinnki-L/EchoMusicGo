// Package everyday_history 实现每日推荐的历史目录与选日曲目端点
// （上游 module/everyday_history.rs）。
package everyday_history

import (
	"context"
	"net/http"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

const (
	// ModeList 只取历史日期目录（不取曲目）。
	ModeList = "list"
	// ModeSong 按 history_name + date 取某一天的曲目。
	ModeSong = "song"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpEverydayHistory, SnakeName: "everyday_history",
		Upstream: "module/everyday_history.rs", OriginHint: "everydayrec.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "everyday_history 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 everyday_history.rs:12-17 的 tagged enum（mode=list / mode=song）。
// List 模式忽略 HistoryName/Date；Song 模式两者都必须有效。
type Query struct {
	Mode        string
	HistoryName string
	Date        string
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// parameters 对齐 everyday_history.rs:82-106：platform=ios 恒带；song 模式额外校验
// history_name 非空、date 为 8 位纯数字。
func (q Query) parameters() (map[string]string, error) {
	params := map[string]string{"platform": "ios"}
	switch q.Mode {
	case ModeList:
		params["mode"] = "list"
	case ModeSong:
		if strings.TrimSpace(q.HistoryName) == "" || !validDate(q.Date) {
			return nil, apierr.New(apierr.KindInput, "历史推荐日期或标识无效")
		}
		params["mode"] = "song"
		params["date"] = q.Date
		params["history_name"] = q.HistoryName
	default:
		return nil, apierr.New(apierr.KindInput, "历史推荐模式无效")
	}
	return params, nil
}

// Execute 对齐 everyday_history.rs:108-119：POST /everyday/api/v1/get_history，
// router=everydayrec.service.kugou.com。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*History, error) {
	params, err := q.parameters()
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/everyday/api/v1/get_history",
		Router: "everydayrec.service.kugou.com", Method: http.MethodPost,
		Params: params,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw, q)
}

// validDate 对齐上游 date.len()==8 且逐字节为 ASCII 数字。
func validDate(s string) bool {
	if len(s) != 8 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
