// Package user_history 对应上游 crates/echo-api/src/module/user_history.rs：
// 最近听歌历史。wire 形态是端点专属——网关返回一页 100 行 songs 加一个
// 不透明 bp 游标；业务 ID 保持十进制字符串，避免 64 位标识在边界丢精度
// （user_history.rs:1-3）。
package user_history

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserHistory,
		SnakeName:  "user_history",
		Upstream:   "module/user_history.rs",
		OriginHint: "gateway.kugou.com /playhistory/v1/get_songs",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_history 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// maxCursorBytes 对齐 user_history.rs:16：回显游标前先限长。
const maxCursorBytes = 4096

// Query 对齐 user_history.rs:18-23。
type Query struct {
	BP *string
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// requestBody 对齐 user_history.rs:172-180：bp 只在 Some 时写入（空串也算 Some）。
type requestBody struct {
	Token          string  `json:"token"`
	UserID         uint64  `json:"userid"`
	SourceClassify string  `json:"source_classify"`
	ToSubdivideSR  uint32  `json:"to_subdivide_sr"`
	BP             *string `json:"bp,omitempty"`
}

// Execute 对齐 user_history.rs:161-192：账号/游标校验 → 明文请求（params 为空）→ Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*HistoryPage, error) {
	if apiErr := requireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	if q.BP != nil && len(*q.BP) > maxCursorBytes {
		return nil, apierr.New(apierr.KindInput, "听歌历史分页游标无效")
	}
	body, err := json.Marshal(requestBody{
		Token:          id.Token,
		UserID:         id.UserID,
		SourceClassify: "app",
		ToSubdivideSR:  1,
		BP:             q.BP,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/playhistory/v1/get_songs",
		Method: http.MethodPost,
		Params: map[string]string{},
		Body:   body,
	})
	if err != nil {
		return nil, asApiError(err)
	}
	page, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return page, nil
}

// requireAccount 对齐 util/relation.rs:8-13：固定文案「请先登录」。
func requireAccount(id apiutil.Identity) *apierr.ApiError {
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return nil
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
