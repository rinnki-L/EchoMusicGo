// Package taskcenter 提供与具体后端无关的后台任务模型与运行器：
// 状态机（排队 → 进行中 → 成功 / 失败 / 取消）、进度上报、用户取消与重试。
//
// 它不发起网络请求、不依赖 ui / services / api：上层（services）把具体工作
// 包装成 Runner 交给 Manager，界面只读取 Snapshot 渲染。这样同一套模型可以
// 承载歌单导入、云盘上传、插件安装等不同后台任务——本仓库当前只接了歌单
// 导入（services/tasks.go），云盘上传 / 插件安装后端尚未接入，不伪造。
//
// 设计要点：
//   - 状态只在 UI 可能观察到的时刻由 Manager 在锁内更新，回调在锁外触发，
//     避免持锁回调重入 Manager。
//   - 取消是协作式的：Cancel 取消 Runner 的 context，Runner 返回后状态才落成
//     「已取消」；期间任务仍显示进行中并带「正在取消…」。
//   - 重试只会重建失败 / 已取消的任务，通过 Spec.Make 拿到全新 Runner，
//     不复用上一次运行的残余状态。
package taskcenter

import (
	"context"
	"sync"
	"time"
)

// Status 是任务的生命周期状态。
type Status int

const (
	// StatusQueued 已创建、尚未开始运行（当前实现创建后立即转 Running，
	// 保留该态供后续带并发上限的调度使用）。
	StatusQueued Status = iota
	// StatusRunning 进行中。
	StatusRunning
	// StatusSucceeded 已成功完成。
	StatusSucceeded
	// StatusFailed 失败，可重试。
	StatusFailed
	// StatusCanceled 已被用户取消。
	StatusCanceled
)

// Active 报告任务是否仍在排队或运行。
func (s Status) Active() bool { return s == StatusQueued || s == StatusRunning }

// Finished 报告任务是否已经结束（成功 / 失败 / 取消）。
func (s Status) Finished() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusCanceled
}

// Task 是任务的一份不可变快照；界面只读它，不持有内部指针。
type Task struct {
	ID         uint64
	Kind       string
	Title      string
	Subtitle   string
	Status     Status
	Done       uint64
	Total      uint64
	HasTotal   bool
	Message    string
	Err        string
	Cancelable bool
	Retryable  bool
	CreatedAt  time.Time
	StartedAt  time.Time
	FinishedAt time.Time
}

// Reporter 让 Runner 在上报进度与消息时无需直接接触 Manager。
type Reporter interface {
	// Progress 上报已完成 / 总数；total 传 0 表示总量未知（不确定进度）。
	Progress(done, total uint64)
	// Message 更新一行人类可读的补充说明。
	Message(msg string)
	// Title 更新任务标题（例如拿到服务端返回的歌单名后）。
	Title(title string)
}

// Runner 是一个可执行的后台任务。ctx 在用户取消时被取消，Runner 应尽快返回。
type Runner interface {
	Run(ctx context.Context, rep Reporter) error
}

// RunnerFunc 把普通函数适配成 Runner。
type RunnerFunc func(ctx context.Context, rep Reporter) error

// Run 实现 Runner。
func (f RunnerFunc) Run(ctx context.Context, rep Reporter) error { return f(ctx, rep) }

// Spec 描述如何创建一个任务。Make 在每次运行（含重试）时调用，返回全新的
// Runner，避免上一次运行的残余状态泄漏到重试。
type Spec struct {
	Kind       string
	Title      string
	Subtitle   string
	Cancelable bool
	Retryable  bool
	Make       func() Runner
}

// Manager 管理一组任务并驱动它们运行。零值不可用，必须用 New。
// 所有导出方法均可并发调用。
type Manager struct {
	mu       sync.Mutex
	seq      uint64
	order    []uint64
	tasks    map[uint64]*entry
	onChange func()
	now      func() time.Time
}

type entry struct {
	task       Task
	makeRunner func() Runner
	cancel     context.CancelFunc
	cancelReq  bool
}

// New 创建一个 Manager。
func New() *Manager {
	return &Manager{tasks: map[uint64]*entry{}, now: time.Now}
}

// OnChange 注册「任意任务状态变化」回调。回调在后台 goroutine 或调用方线程
// 上触发，实现方必须把它切到 UI 线程（见接线层 wins.update）。
func (m *Manager) OnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// changed 在锁外触发回调，避免持有 Manager 锁时重入。
func (m *Manager) changed() {
	m.mu.Lock()
	fn := m.onChange
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// Add 创建一个任务并立即开始运行，返回任务 ID。
func (m *Manager) Add(spec Spec) uint64 {
	m.mu.Lock()
	m.seq++
	id := m.seq
	e := &entry{
		task: Task{
			ID:         id,
			Kind:       spec.Kind,
			Title:      spec.Title,
			Subtitle:   spec.Subtitle,
			Status:     StatusQueued,
			Cancelable: spec.Cancelable,
			Retryable:  spec.Retryable,
			CreatedAt:  m.now(),
		},
		makeRunner: spec.Make,
	}
	m.tasks[id] = e
	m.order = append(m.order, id)
	m.mu.Unlock()

	m.start(id)
	return id
}

// start 在后台运行任务 id（新任务或重试）。每次运行都用新的 context 与 Runner。
func (m *Manager) start(id uint64) {
	m.mu.Lock()
	e, ok := m.tasks[id]
	if !ok || e.makeRunner == nil {
		m.mu.Unlock()
		return
	}
	runner := e.makeRunner()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	e.cancelReq = false
	e.task.Status = StatusRunning
	e.task.StartedAt = m.now()
	e.task.FinishedAt = time.Time{}
	e.task.Err = ""
	e.task.Done = 0
	e.task.Total = 0
	e.task.HasTotal = false
	e.task.Message = ""
	m.mu.Unlock()

	m.changed()

	go func() {
		err := runner.Run(ctx, &reporter{m: m, id: id})
		m.finish(id, err)
	}()
}

// finish 在 Runner 返回后落定终态：取消优先于失败，失败优先于成功。
func (m *Manager) finish(id uint64, err error) {
	m.mu.Lock()
	e, ok := m.tasks[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	canceled := e.cancelReq
	switch {
	case canceled:
		e.task.Status = StatusCanceled
		e.task.Message = "已取消"
	case err != nil:
		e.task.Status = StatusFailed
		e.task.Err = err.Error()
	default:
		e.task.Status = StatusSucceeded
	}
	e.task.FinishedAt = m.now()
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	m.mu.Unlock()
	m.changed()
}

// Cancel 请求取消一个进行中 / 排队中的任务。取消是协作式的：状态在 Runner
// 返回后变为「已取消」，期间任务仍显示进行中并标记「正在取消…」。
func (m *Manager) Cancel(id uint64) {
	m.mu.Lock()
	e, ok := m.tasks[id]
	if !ok || !e.task.Status.Active() {
		m.mu.Unlock()
		return
	}
	e.cancelReq = true
	e.task.Message = "正在取消…"
	cancel := e.cancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.changed()
}

// Retry 重新运行一个失败或已取消的任务。成功的任务不受影响；进行中的任务
// 会被忽略（先 Cancel 再 Retry）。
func (m *Manager) Retry(id uint64) {
	m.mu.Lock()
	e, ok := m.tasks[id]
	if !ok || (e.task.Status != StatusFailed && e.task.Status != StatusCanceled) {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	m.start(id)
}

// Remove 从列表移除一个已结束的任务；进行中的任务不会被移除。
func (m *Manager) Remove(id uint64) {
	m.mu.Lock()
	e, ok := m.tasks[id]
	if !ok || !e.task.Status.Finished() {
		m.mu.Unlock()
		return
	}
	delete(m.tasks, id)
	kept := m.order[:0]
	for _, x := range m.order {
		if x != id {
			kept = append(kept, x)
		}
	}
	m.order = kept
	m.mu.Unlock()
	m.changed()
}

// Snapshot 返回按创建顺序排列的任务副本（包括已结束的任务）。
func (m *Manager) Snapshot() []Task {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Task, 0, len(m.order))
	for _, id := range m.order {
		if e, ok := m.tasks[id]; ok {
			out = append(out, e.task)
		}
	}
	return out
}

// setProgress 更新进度；只有进行中的任务会接受上报（终态后迟到的上报被忽略）。
func (m *Manager) setProgress(id, done, total uint64) {
	m.mu.Lock()
	e, ok := m.tasks[id]
	changed := false
	if ok && e.task.Status.Active() {
		e.task.Done = done
		if total > 0 {
			e.task.Total = total
			e.task.HasTotal = true
		}
		changed = true
	}
	m.mu.Unlock()
	if changed {
		m.changed()
	}
}

// setMessage 更新补充说明；同样只接受进行中的任务。
func (m *Manager) setMessage(id uint64, msg string) {
	m.mu.Lock()
	e, ok := m.tasks[id]
	changed := false
	if ok && e.task.Status.Active() {
		e.task.Message = msg
		changed = true
	}
	m.mu.Unlock()
	if changed {
		m.changed()
	}
}

// setTitle 更新任务标题；只接受进行中的任务。
func (m *Manager) setTitle(id uint64, title string) {
	if title == "" {
		return
	}
	m.mu.Lock()
	e, ok := m.tasks[id]
	changed := false
	if ok && e.task.Status.Active() {
		e.task.Title = title
		changed = true
	}
	m.mu.Unlock()
	if changed {
		m.changed()
	}
}

// reporter 是交给 Runner 的进度上报器，把上报转给 Manager。
type reporter struct {
	m  *Manager
	id uint64
}

func (r *reporter) Progress(done, total uint64) { r.m.setProgress(r.id, done, total) }
func (r *reporter) Message(msg string)          { r.m.setMessage(r.id, msg) }
func (r *reporter) Title(title string)          { r.m.setTitle(r.id, title) }
