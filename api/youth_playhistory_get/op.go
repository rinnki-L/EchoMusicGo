// Package youth_playhistory_get 对应上游 module/youth_playhistory_get.rs：
// 概念云历史（独立于 user_history 的 /playhistory/youth/v1/get_songs）。
// op=0 是删除墓碑，不是一次播放；游标与完成态彼此独立。
package youth_playhistory_get

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/api/youthkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpYouthPlayhistoryGet,
		SnakeName:  "youth_playhistory_get",
		Upstream:   "module/youth_playhistory_get.rs",
		OriginHint: "gateway.kugou.com /playhistory/youth/v1/get_songs",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "youth_playhistory_get 查询类型不匹配")
			}
			client, ok := c.(youthkit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "youth_playhistory_get 缺少概念请求传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// maxCursorBytes 对齐 youth_playhistory_get.rs:20：回显分页游标前先限长。
const maxCursorBytes = 4096

// Query 对齐 youth_playhistory_get.rs:12-16（deny_unknown_fields）。
type Query struct {
	BP *string
}

// Execute 对齐 youth_playhistory_get.rs:129-166。
func Execute(ctx context.Context, client youthkit.Client, id apiutil.Identity, q Query) (*Page, error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if q.BP != nil && len(*q.BP) > maxCursorBytes {
		return nil, apierr.New(apierr.KindInput, "听歌历史分页游标无效")
	}
	now := uint64(time.Now().Unix())
	params := youthkit.Common(id, now)
	params["userid"] = strconv.FormatUint(id.UserID, 10)
	params["token"] = id.Token
	params["type"] = "1"
	if q.BP != nil && *q.BP != "" {
		params["bp"] = *q.BP
	}
	raw, apiErr := youthkit.Send(ctx, client, id, false, "/playhistory/youth/v1/get_songs", http.MethodGet, params, nil, "HistoryFetchProtocol")
	if apiErr != nil {
		return nil, apiErr
	}
	page, cerr := Convert(raw)
	if cerr != nil {
		return nil, cerr
	}
	return page, nil
}
