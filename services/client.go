package services

// 业务编排对协议层的最小依赖：只要求一次端点调用，不暴露 *apiutil.Client。
// apiutil.Client 与各端点的 Client 接口都满足它，测试注入假实现即可断言
// 请求装配与响应处理，不碰网络。
//
// 依赖方向：services → api/domain/apiutil/store/player（见
// docs/architecture/01-architecture.md §2），本文件不 import ui。

import (
	"context"

	"probe/apiutil"
)

// EndpointCaller 是一次端点请求的最小传输接口。
// apiutil.Client 天然满足；services 内部各 service 都通过它取数据。
type EndpointCaller interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}
