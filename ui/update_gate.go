package ui

import "sync"

// updateGate 把「状态变更」串行到帧线程，等价于真实窗口的 win.Update。
//
// 生产环境 deps.Update 是 win.Update：后台 goroutine 只投递，回调在主线程、
// 下一帧之前执行。没有窗口时（NewShell 的默认值、Tester）以前是 `fn()` 直接
// 在后台 goroutine 上跑，于是 applyXxx 写 Shell 字段与测试线程的 Frame() 帧
// 构建并发，-race 下必报（LESSON.md §五）。这里让默认路径与真实窗口同构：
//
//   - 任何 goroutine 调用 post 都只入队，绝不就地执行——后台 goroutine 因此
//     永远不碰 Shell 字段；
//   - 每帧开头（View 入口）在帧线程上把队列里的回调依次执行完。
//
// 这不是给动画加全局锁：帧内点击处理等同步路径不经过闸门，动画帧照旧。
// 等待异步结果的测试用「循环 Frame 直到状态变化」的方式驱动，与
// pumpUpdates / waitQueueLists 同构。
type updateGate struct {
	mu      sync.Mutex
	pending []func()
}

// post 是 Shell.update 在没有真实窗口时的实现：只入队，由下一帧执行。
func (g *updateGate) post(fn func()) {
	g.mu.Lock()
	g.pending = append(g.pending, fn)
	g.mu.Unlock()
}

// frame 在视图入口调用：在帧线程上执行所有排队回调，并返回帧结束钩子
// （供 defer）。帧内新到的回调留到下一帧，避免在构建途中改状态。
func (g *updateGate) frame() func() {
	g.mu.Lock()
	batch := g.pending
	g.pending = nil
	g.mu.Unlock()
	for _, fn := range batch {
		fn()
	}
	return func() {}
}
