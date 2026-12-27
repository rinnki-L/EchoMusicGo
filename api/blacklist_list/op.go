package blacklist_list

import (
	"context"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpBlacklistList,
		SnakeName:  "blacklist_list",
		Upstream:   "module/blacklist_list.rs",
		OriginHint: "relationuser.kugou.com /v2/get_list_items (KG-TID=473)",
		NewQuery:   func() any { return &Query{Label: LabelSong} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "blacklist_list 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 blacklist_list.rs:31-36（deny_unknown_fields：label/page/page_size）。
type Query struct {
	Label    Label
	Page     uint32
	PageSize uint32
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Valid 校验 label 取值（对齐 serde enum 反序列化拒绝非法值）。
func (l Label) Valid() bool { return l == LabelSong || l == LabelSinger }

// Execute 对齐 blacklist_list.rs:167-190：分页校验 → Send → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*BlacklistPage, error) {
	if !q.Label.Valid() {
		return nil, apierr.New(apierr.KindInput, "黑名单标签无效")
	}
	if q.Page == 0 || q.PageSize == 0 || q.PageSize > 500 {
		return nil, apierr.New(apierr.KindInput, "黑名单分页参数无效")
	}
	var timestamp uint64
	if len(now) > 0 {
		timestamp = now[0]
	} else {
		timestamp = uint64(time.Now().Unix())
	}
	raw, err := Send(ctx, client, id, q.Label, map[string]any{
		"page":     q.Page,
		"pagesize": q.PageSize,
	}, false, timestamp)
	if err != nil {
		return nil, err
	}
	page, apiErr := Convert(raw, q.Label)
	if apiErr != nil {
		return nil, apiErr
	}
	return page, nil
}
