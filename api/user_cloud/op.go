package user_cloud

import (
	"context"

	"probe/api"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserCloud,
		SnakeName:  "user_cloud",
		Upstream:   "module/user_cloud.rs",
		OriginHint: "mcloudservice.kugou.com /v1/get_list",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_cloud 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_cloud 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 user_cloud.rs:20-24（page、page_size 均必填，无缺省）。
type Query struct {
	Page     uint32
	PageSize uint32
}

// Client 需要模式化传输以实现 request_mcloud（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// 测试缝：固定信封 seed 与秒级时钟，便于断言请求/响应可逆。
var (
	newEnvelope = apiutil.NewPlaylistEnvelope
	nowSeconds  = func() uint64 { return cloudlist.NowSeconds() }
)

// Execute 对齐 user_cloud.rs:345-383：账号/分页校验 → AES 信封 POST /v1/get_list → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*CloudFilesPage, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if q.Page == 0 || q.PageSize < 1 || q.PageSize > 100 {
		return nil, apierr.New(apierr.KindInput, "云盘分页参数无效")
	}
	body := map[string]any{
		"page":     q.Page,
		"pagesize": q.PageSize,
		"getkmr":   1,
	}
	plain, apiErr := requestCloud(ctx, client, id, "/v1/get_list", body, nowSeconds(), mcloudHeaders(), false)
	if apiErr != nil {
		return nil, apiErr
	}
	page, apiErr := Convert(plain, q.Page, q.PageSize)
	if apiErr != nil {
		return nil, apiErr
	}
	return page, nil
}
