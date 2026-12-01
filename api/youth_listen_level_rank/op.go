// Package youth_listen_level_rank 对齐上游 module/youth_listen_level_rank.rs：
// 概念 H5 听歌等级榜（与主站等级/VIP 成长值相互独立）。
package youth_listen_level_rank

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpYouthListenLevelRank,
		SnakeName:  "youth_listen_level_rank",
		Upstream:   "module/youth_listen_level_rank.rs",
		OriginHint: "userinfoservice.kugou.com /v1/youth/get_rank_list",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "youth_listen_level_rank 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "youth_listen_level_rank 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐上游 Query：rank_type 仅 2..=4，page>=1，page_size 1..=100。
type Query struct {
	RankType uint32
	Page     uint32
	PageSize uint32
}

// Client 需要 request_h5 式传输（cloud + clear_defaults，签名由端点自带）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// nowMS 对齐 request::unix_milliseconds；测试可注入固定值。
var nowMS = func() uint64 { return uint64(time.Now().UnixMilli()) }

// plainBody 对齐上游 Plain 结构体的字段顺序（签名覆盖其序列化字节）。
type plainBody struct {
	Token    string `json:"token"`
	Page     uint32 `json:"page"`
	PageSize uint32 `json:"page_size"`
	RankType uint32 `json:"rank_type"`
	BusiType string `json:"busi_type"`
	GetType  uint32 `json:"get_type"`
}

// body 对齐上游 Body 结构体字段顺序：userid/p/params。
type body struct {
	Userid string `json:"userid"`
	P      string `json:"p"`
	Params string `json:"params"`
}

// Execute 对齐 youth_listen_level_rank.rs:210-295。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*RankPage, error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if q.RankType < 2 || q.RankType > 4 || q.Page == 0 || q.PageSize < 1 || q.PageSize > 100 {
		return nil, apierr.New(apierr.KindInput, "排行榜分页参数无效")
	}
	timestamp := nowMS()
	if len(now) > 0 {
		timestamp = now[0]
	}
	plain, err := json.Marshal(plainBody{
		Token:    id.Token,
		Page:     q.Page,
		PageSize: q.PageSize,
		RankType: q.RankType,
		BusiType: "concept",
		GetType:  3,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	p, parameters, err := apiutil.H5ParameterEnvelope(plain, timestamp)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(body{Userid: strconv.FormatUint(id.UserID, 10), P: p, Params: parameters})
	if err != nil {
		return nil, apierr.Encoding()
	}
	params := map[string]string{
		"appid":      "3116",
		"clientver":  "11621",
		"clienttime": strconv.FormatUint(timestamp, 10),
		"srcappid":   "2919",
		"userid":     strconv.FormatUint(id.UserID, 10),
		"token":      id.Token,
		"mid":        id.MID,
		"uuid":       "-",
		"dfid":       id.DFID,
	}
	// 上游 signature::web(&parameters, &body)：H5 盐 + 排序 key=value + body。
	params["signature"] = apiutil.SignatureWeb(params, encoded)

	ep := apiutil.Endpoint{
		Origin: apiutil.OriginConceptUserInfo,
		Path:   "/v1/youth/get_rank_list",
		Router: "userinfoservice.kugou.com",
		Method: http.MethodPost,
		Params: params,
		Body:   encoded,
		Headers: map[string]string{
			"User-Agent":      "Android16-1070-11621-130-0-mobileCallProtocol-wifi",
			"Content-Type":    "application/json",
			"KG-THash":        "26c94b9",
			"KG-Rec":          "1",
			"KG-RC":           "1",
			"KG-RFB":          "0",
			"KG-FAKE":         strconv.FormatUint(id.UserID, 10),
			"KG-CLIENTTIMEMS": strconv.FormatUint(timestamp, 10),
		},
	}
	raw, err := client.RequestEndpointMode(ctx, id, ep, apiutil.ModeDiscovery)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
