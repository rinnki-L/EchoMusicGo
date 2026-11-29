// Package api 是协议层的单一入口：注册表（registry.go）+ 端点契约类型。
//
// 设计目标：上游 echo-api 的 134 个 operation 集中登记在一张表里，替代上游
// Request 枚举 + execute_request 大 match + api_routes 白名单的三处手工同步。
// 见 docs/architecture/01-architecture.md §4。
package api

import (
	"context"

	"probe/apiutil"
)

// Operation 是端点标识。常量集见 03-api-catalog.md 的 134 条清单。
// 值采用上游 serde operation 的 snake_case，便于与上游对照。
type Operation string

// Operation 常量。首批只登记已实现的两个；后续按 03-api-catalog.md 逐批补充。
const (
	OpSearch           Operation = "search"
	OpSongUrlAuthMerge Operation = "song_url_auth_merge"
)

// Client 是端点 Execute 依赖的最小传输接口。
// apiutil.Client 天然满足；测试注入假实现以断言请求装配。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Handler 是端点的统一执行签名。Query 用 any，由注册项保证与端点的具体类型对应。
// 返回 any 是端点产出的稳定 DTO（由 endpoint 包定义，ui/services 消费）。
type Handler func(ctx context.Context, c Client, id apiutil.Identity, query any) (dto any, err error)

// Entry 是注册表的元数据，既用于执行分发，也用于机检与跟进上游更新。
type Entry struct {
	Op         Operation // 本包 Operation 常量
	SnakeName  string    // 上游 operation 值（snake_case），与 Op 值一致便于对照
	Upstream   string    // 上游源文件，如 "module/search.rs"
	NewQuery   func() any
	Handler    Handler
	OriginHint string // 文档用途，不参与传输
}
