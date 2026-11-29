// Package lyric 实现 EchoMusicNext crates/echo-api/src/module/lyric.rs 的歌词下载端点。
// 逐行对照 Rust 移植：只透传 base64 文档，不在本层解析 KRC/LRC。
package lyric

import (
	"context"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLyric,
		SnakeName:  "lyric",
		Upstream:   "module/lyric.rs",
		OriginHint: "lyrics",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "lyric 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 lyric.rs:8-13：id 与 accesskey 均为必填非空字符串。
type Query struct {
	ID        string
	AccessKey string
}

// Client 是 RequestEndpoint 的最小接口，apiutil.Client 天然满足；测试注入假实现。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 lyric.rs:53-83：校验入参 → 请求 endpoint → Convert（不做编码/解析）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*DownloadedLyrics, error) {
	// lyric.rs:58-60：只检查空串，不 trim（逐字对齐上游 is_empty）。
	if q.ID == "" || q.AccessKey == "" {
		return nil, apierr.New(apierr.KindInput, "歌词标识不完整")
	}
	// lyric.rs:61-80：Origin::Lyrics / GET /download / 6 个固定参数。
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginLyrics,
		Path:   "/download",
		Method: http.MethodGet,
		Params: map[string]string{
			"ver":       "1",
			"client":    "android",
			"id":        q.ID,
			"accesskey": q.AccessKey,
			"fmt":       "krc",
			"charset":   "utf8",
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
