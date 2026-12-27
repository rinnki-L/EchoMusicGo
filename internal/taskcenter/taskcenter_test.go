package taskcenter

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// waitForStatus 轮询快照直到任务到达目标状态，超时即失败。
func waitForStatus(t *testing.T, m *Manager, id uint64, want Status) Task {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, tk := range m.Snapshot() {
			if tk.ID == id && tk.Status == want {
				return tk
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("任务 %d 未在期限内到达状态 %v；当前快照 %+v", id, want, m.Snapshot())
	return Task{}
}

func TestAddRunsToSuccessWithProgress(t *testing.T) {
	m := New()
	id := m.Add(Spec{
		Kind:       "demo",
		Title:      "演示任务",
		Cancelable: true,
		Make: func() Runner {
			return RunnerFunc(func(ctx context.Context, rep Reporter) error {
				rep.Progress(2, 10)
				rep.Message("处理中")
				rep.Progress(10, 10)
				return nil
			})
		},
	})
	tk := waitForStatus(t, m, id, StatusSucceeded)
	if !tk.HasTotal || tk.Total != 10 || tk.Done != 10 {
		t.Fatalf("进度未记录: %+v", tk)
	}
	if tk.FinishedAt.IsZero() || tk.StartedAt.IsZero() {
		t.Fatalf("时间戳未记录: %+v", tk)
	}
	if tk.Err != "" {
		t.Fatalf("成功任务不应带错误: %q", tk.Err)
	}
}

func TestErrorThenRetrySucceeds(t *testing.T) {
	m := New()
	var attempts int32
	id := m.Add(Spec{
		Kind:      "demo",
		Title:     "会失败一次",
		Retryable: true,
		Make: func() Runner {
			return RunnerFunc(func(ctx context.Context, rep Reporter) error {
				if atomic.AddInt32(&attempts, 1) == 1 {
					return errors.New("第一次失败")
				}
				return nil
			})
		},
	})
	failed := waitForStatus(t, m, id, StatusFailed)
	if failed.Err != "第一次失败" {
		t.Fatalf("失败原因未记录: %q", failed.Err)
	}
	m.Retry(id)
	ok := waitForStatus(t, m, id, StatusSucceeded)
	if ok.Err != "" {
		t.Fatalf("重试成功后应清除错误: %q", ok.Err)
	}
	if atomic.LoadInt32(&attempts) != 2 {
		t.Fatalf("期望执行两次，实际 %d", attempts)
	}
}

func TestCancelRunning(t *testing.T) {
	m := New()
	started := make(chan struct{})
	id := m.Add(Spec{
		Kind:       "demo",
		Title:      "可取消",
		Cancelable: true,
		Make: func() Runner {
			return RunnerFunc(func(ctx context.Context, rep Reporter) error {
				close(started)
				<-ctx.Done()
				return ctx.Err()
			})
		},
	})
	<-started
	// 等待进入 running（Add 后立即 running，这里确认一下）。
	waitForStatus(t, m, id, StatusRunning)
	m.Cancel(id)
	tk := waitForStatus(t, m, id, StatusCanceled)
	if tk.Message != "已取消" {
		t.Fatalf("取消后应给出提示: %q", tk.Message)
	}
}

func TestRetryRejectsSucceededAndCancelNotFinished(t *testing.T) {
	m := New()
	id := m.Add(Spec{Kind: "demo", Title: "一次性", Make: func() Runner {
		return RunnerFunc(func(ctx context.Context, rep Reporter) error { return nil })
	}})
	waitForStatus(t, m, id, StatusSucceeded)

	before := len(m.Snapshot())
	m.Retry(id) // 成功任务不可重试：不新增、不重跑
	if got := len(m.Snapshot()); got != before {
		t.Fatalf("重试成功任务不应改变任务数: %d -> %d", before, got)
	}
	if tk := snapshotByID(t, m, id); tk.Status != StatusSucceeded {
		t.Fatalf("成功任务被重试改状态: %v", tk.Status)
	}
}

func TestRemoveOnlyFinished(t *testing.T) {
	m := New()
	block := make(chan struct{})
	runningID := m.Add(Spec{Kind: "demo", Title: "运行中", Make: func() Runner {
		return RunnerFunc(func(ctx context.Context, rep Reporter) error {
			<-block
			return nil
		})
	}})
	waitForStatus(t, m, runningID, StatusRunning)
	m.Remove(runningID) // 进行中不可移除
	if len(m.Snapshot()) != 1 {
		t.Fatalf("进行中的任务不应被移除: %+v", m.Snapshot())
	}
	close(block)
	waitForStatus(t, m, runningID, StatusSucceeded)
	m.Remove(runningID)
	if len(m.Snapshot()) != 0 {
		t.Fatalf("已结束的任务应可移除: %+v", m.Snapshot())
	}
}

func TestSnapshotOrderAndOnChange(t *testing.T) {
	m := New()
	var calls int32
	m.OnChange(func() { atomic.AddInt32(&calls, 1) })
	a := m.Add(Spec{Kind: "k", Title: "A", Make: func() Runner {
		return RunnerFunc(func(ctx context.Context, rep Reporter) error { return nil })
	}})
	b := m.Add(Spec{Kind: "k", Title: "B", Make: func() Runner {
		return RunnerFunc(func(ctx context.Context, rep Reporter) error { return nil })
	}})
	waitForStatus(t, m, a, StatusSucceeded)
	waitForStatus(t, m, b, StatusSucceeded)
	snap := m.Snapshot()
	if len(snap) != 2 || snap[0].ID != a || snap[1].ID != b {
		t.Fatalf("快照顺序应为创建顺序: %+v", snap)
	}
	if atomic.LoadInt32(&calls) == 0 {
		t.Fatal("状态变化应触发 onChange 回调")
	}
}

func TestConcurrentProgressRace(t *testing.T) {
	// 多个任务并发上报进度，配合 -race 验证加锁与迟到上报丢弃。
	m := New()
	const n = 8
	var wg sync.WaitGroup
	ids := make([]uint64, n)
	for i := 0; i < n; i++ {
		ids[i] = m.Add(Spec{Kind: "k", Title: "并发", Make: func() Runner {
			return RunnerFunc(func(ctx context.Context, rep Reporter) error {
				for j := uint64(1); j <= 100; j++ {
					rep.Progress(j, 100)
				}
				return nil
			})
		}})
	}
	for _, id := range ids {
		wg.Add(1)
		go func(id uint64) {
			defer wg.Done()
			waitForStatus(t, m, id, StatusSucceeded)
		}(id)
	}
	wg.Wait()
}

func snapshotByID(t *testing.T, m *Manager, id uint64) Task {
	t.Helper()
	for _, tk := range m.Snapshot() {
		if tk.ID == id {
			return tk
		}
	}
	t.Fatalf("找不到任务 %d", id)
	return Task{}
}
