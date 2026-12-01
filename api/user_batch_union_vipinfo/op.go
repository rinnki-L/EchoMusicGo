// Package user_batch_union_vipinfo 实现批量作者会员查询。
//
// 上游基准是 6635fda（470c938 之后的字段变更版）：wire 仍读 busi_type/is_paid_vip，
// 但 DTO 已改为 business/paid/paid_code；本包按新版字段移植，不照 470c938 的旧结构。
// 逐字对照 crates/echo-api/src/module/user_batch_union_vipinfo.rs（6635fda）。
package user_batch_union_vipinfo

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
		Op:         api.OpUserBatchUnionVipinfo,
		SnakeName:  "user_batch_union_vipinfo",
		Upstream:   "module/user_batch_union_vipinfo.rs",
		OriginHint: "vip",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_batch_union_vipinfo 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐上游 Query：user_ids（Vec<u64>，1..=20）。
type Query struct {
	UserIDs []uint64
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足，测试注入假实现）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 6635fda 版 user_batch_union_vipinfo.rs:82-88：
// 空列表/超过 20 人 → input 错误；匿名设备签名请求（Origin=Vip）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]AuthorProducts, error) {
	if len(q.UserIDs) == 0 || len(q.UserIDs) > 20 {
		return nil, apierr.New(apierr.KindInput, "作者会员每批最多20人")
	}
	// 上游 json!({...}) 经 serde_json::Map(BTreeMap) 按键排序；Go 的 map 序列化同序。
	body, err := json.Marshal(map[string]any{
		"get_type":    "2",
		"busi_type":   "concept",
		"useridlist":  q.UserIDs,
		"clientappid": "",
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginVip,
		Path:   "/v2/batch_union_vipinfo",
		Method: http.MethodPost,
		Body:   body,
		Headers: map[string]string{
			"Content-Type": "application/json; charset=utf-8",
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
