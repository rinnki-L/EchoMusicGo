package api

import (
	"fmt"
	"sync"
)

var (
	registryMu sync.RWMutex
	registry   = map[Operation]Entry{}
)

// Register 登记一个端点。重复注册或字段不完整会在开发期直接 panic，
// 让"加了端点忘了改表"这类错误第一时间暴露，而不是运行到一半才发现。
func Register(e Entry) {
	if e.Op == "" {
		panic("api.Register: Op 不能为空")
	}
	if e.SnakeName == "" {
		panic(fmt.Sprintf("api.Register: %s 缺 SnakeName", e.Op))
	}
	if e.Upstream == "" {
		panic(fmt.Sprintf("api.Register: %s 缺 Upstream", e.Op))
	}
	if e.NewQuery == nil || e.Handler == nil {
		panic(fmt.Sprintf("api.Register: %s 缺 NewQuery/Handler", e.Op))
	}
	if string(e.Op) != e.SnakeName {
		panic(fmt.Sprintf("api.Register: %s 的 Op 与 SnakeName(%s) 不一致", e.Op, e.SnakeName))
	}

	registryMu.Lock()
	defer registryMu.Unlock()
	if _, dup := registry[e.Op]; dup {
		panic(fmt.Sprintf("api.Register: 重复注册 %s", e.Op))
	}
	registry[e.Op] = e
}

// Lookup 按 Operation 查注册项。
func Lookup(op Operation) (Entry, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	e, ok := registry[op]
	return e, ok
}

// All 返回当前已注册端点的快照（无序，调用方不应依赖顺序）。
func All() []Entry {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]Entry, 0, len(registry))
	for _, e := range registry {
		out = append(out, e)
	}
	return out
}
