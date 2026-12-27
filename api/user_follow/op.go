package user_follow

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"probe/api"
	"probe/api/socialkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserFollow,
		SnakeName:  "user_follow",
		Upstream:   "module/user_follow.rs",
		OriginHint: "gateway.kugou.com /v4/follow_list (x-router relationuser.kugou.com)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_follow 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 无字段：关注列表固定取当前账号。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// body 字段顺序对齐 user_follow.rs:110-114 的 json! 字面量顺序。
type requestBody struct {
	Merge        uint32 `json:"merge"`
	NeedIdenType uint32 `json:"need_iden_type"`
	ExtParams    string `json:"ext_params"`
	UserID       uint64 `json:"userid"`
	Type         uint32 `json:"type"`
	IDType       uint32 `json:"id_type"`
	P            string `json:"p"`
}

// Execute 对齐 user_follow.rs:100-137：账号校验 → portrait → POST /v4/follow_list。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*domain.SocialPage, error) {
	if apiErr := socialkit.RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	var timestamp uint64
	if len(now) > 0 {
		timestamp = now[0]
	} else {
		timestamp = uint64(time.Now().Unix())
	}
	p, err := socialkit.Portrait(id.Token, timestamp)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(requestBody{
		Merge:        2,
		NeedIdenType: 1,
		ExtParams:    "k_pic,jumptype,singerid,score",
		UserID:       id.UserID,
		Type:         0,
		IDType:       0,
		P:            p,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v4/follow_list",
		Router: "relationuser.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{"plat": "1"},
		Body:   body,
	})
	if err != nil {
		return nil, err
	}
	page, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return page, nil
}
