package user_visitors

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/api/socialkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserVisitors,
		SnakeName:  "user_visitors",
		Upstream:   "module/user_visitors.rs",
		OriginHint: "gateway.kugou.com /v2/get_visitors (x-router usercenter.kugou.com, request_grade)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			if _, ok := q.(*Query); !ok {
				return nil, apierr.New(apierr.KindInput, "user_visitors 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_visitors 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, Query{})
		},
	})
}

// Query 无字段：访客首页固定取当前账号。
type Query struct{}

// Client 需要模式化传输实现 request_grade（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, opts apiutil.RequestMode) ([]byte, error)
}

// body 字段顺序对齐 user_visitors.rs:132-135。
type requestBody struct {
	UserID  uint64 `json:"userid"`
	TUserID uint64 `json:"t_userid"`
	P       string `json:"p"`
	Page    uint32 `json:"page"`
}

// Execute 对齐 user_visitors.rs:127-167：request_grade + 自带 android 签名 query。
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
	p, err := socialkit.PortraitWithTarget(id.Token, timestamp, id.UserID)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(requestBody{UserID: id.UserID, TUserID: id.UserID, P: p, Page: 1})
	if err != nil {
		return nil, apierr.Encoding()
	}
	params := map[string]string{
		"dfid":       id.DFID,
		"plat":       "1",
		"clienttime": strconv.FormatUint(timestamp, 10),
		"mid":        id.MID,
		"uuid":       "-",
		"clientver":  "10672",
		"appid":      "3116",
	}
	params["signature"] = apiutil.SignatureAndroid(params, body)
	raw, err := client.RequestEndpointMode(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/get_visitors",
		Router: "usercenter.kugou.com",
		Method: http.MethodPost,
		Params: params,
		Body:   body,
		Headers: map[string]string{
			"Content-Type": "text/plain; charset=ISO-8859-1",
			"User-Agent":   "Android15-1070-10672-201-0-User-wifi",
			"KG-RC":        "1",
			"KG-Rec":       "1",
			"KG-THash":     "3980f3c",
		},
	}, apiutil.ModeComment)
	if err != nil {
		return nil, err
	}
	page, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return page, nil
}
