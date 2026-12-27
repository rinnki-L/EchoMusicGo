package services

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"probe/api/import_playlist"
	"probe/internal/taskcenter"
)

// fakeImportOps 是 ImportTaskOps 的测试替身。
type fakeImportOps struct {
	linkCalls   int32
	linkErr     error
	linkTask    *import_playlist.ImportTask
	statusSeq   []import_playlist.ImportTask
	statusCalls int32
	statusErr   error
}

func (f *fakeImportOps) ImportLink(_ context.Context, _ string) (*import_playlist.ImportTask, error) {
	atomic.AddInt32(&f.linkCalls, 1)
	if f.linkErr != nil {
		return nil, f.linkErr
	}
	return f.linkTask, nil
}

func (f *fakeImportOps) ImportStatus(_ context.Context, _ []uint64) ([]import_playlist.ImportTask, error) {
	if f.statusErr != nil {
		return nil, f.statusErr
	}
	i := int(atomic.AddInt32(&f.statusCalls, 1)) - 1
	if i >= len(f.statusSeq) {
		i = len(f.statusSeq) - 1
	}
	if i < 0 {
		return nil, nil
	}
	return []import_playlist.ImportTask{f.statusSeq[i]}, nil
}

func impU64(v uint64) *uint64 { return &v }

// waitTaskStatus 轮询快照直到任务到达目标状态或超时。
func waitTaskStatus(t *testing.T, svc *TaskService, id uint64, want taskcenter.Status) taskcenter.Task {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, tk := range svc.Snapshot() {
			if tk.ID == id && tk.Status == want {
				return tk
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("任务 %d 未在期限内到达状态 %v；当前 %+v", id, want, svc.Snapshot())
	return taskcenter.Task{}
}

func TestTaskImportSuccessProgress(t *testing.T) {
	ops := &fakeImportOps{
		linkTask: &import_playlist.ImportTask{TaskID: impU64(7), Title: "我的歌单"},
		statusSeq: []import_playlist.ImportTask{
			{TaskID: impU64(7), Total: impU64(3), Imported: impU64(1)},
			{TaskID: impU64(7), Total: impU64(3), Imported: impU64(3), Missed: impU64(0)},
		},
	}
	svc := NewTaskService(ops)
	svc.pollInterval = time.Millisecond
	id := svc.StartImport("https://music.kugou.com/playlist/1")

	tk := waitTaskStatus(t, svc, id, taskcenter.StatusSucceeded)
	if !tk.HasTotal || tk.Total != 3 || tk.Done != 3 {
		t.Fatalf("进度未正确记录: %+v", tk)
	}
	if tk.Title != "我的歌单" {
		t.Fatalf("标题应更新为服务端歌单名: %q", tk.Title)
	}
	if !strings.Contains(tk.Message, "导入完成") {
		t.Fatalf("完成消息不符: %q", tk.Message)
	}
}

func TestTaskImportLinkErrorThenRetry(t *testing.T) {
	ops := &fakeImportOps{
		linkErr:   errors.New("提交失败"),
		statusSeq: []import_playlist.ImportTask{{TaskID: impU64(9), Total: impU64(1), Imported: impU64(1)}},
	}
	svc := NewTaskService(ops)
	svc.pollInterval = time.Millisecond
	id := svc.StartImport("https://music.kugou.com/playlist/1")

	failed := waitTaskStatus(t, svc, id, taskcenter.StatusFailed)
	if failed.Err == "" {
		t.Fatal("失败任务应记录错误原因")
	}
	// 修好端点后重试：第二次 ImportLink 成功，状态轮询到完成。
	ops.linkErr = nil
	ops.linkTask = &import_playlist.ImportTask{TaskID: impU64(9), Title: "重试歌单"}
	svc.Retry(id)
	ok := waitTaskStatus(t, svc, id, taskcenter.StatusSucceeded)
	if ok.Err != "" {
		t.Fatalf("重试成功后应清除错误: %q", ok.Err)
	}
	if atomic.LoadInt32(&ops.linkCalls) != 2 {
		t.Fatalf("应提交两次，实际 %d", ops.linkCalls)
	}
}

func TestTaskImportCancel(t *testing.T) {
	ops := &fakeImportOps{
		linkTask:  &import_playlist.ImportTask{TaskID: impU64(11), Title: "慢任务"},
		statusSeq: []import_playlist.ImportTask{{TaskID: impU64(11), Total: impU64(100), Imported: impU64(1)}},
	}
	svc := NewTaskService(ops)
	// 轮询间隔很短、上限调大：首轮状态很快返回但永不完成（Imported 恒为 1），
	// 任务会一直处于进行中，便于在轮询间隙取消。
	svc.pollInterval = 2 * time.Millisecond
	svc.maxPolls = 1 << 20
	id := svc.StartImport("https://music.kugou.com/playlist/1")
	// 等首个状态返回。
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&ops.statusCalls) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	svc.Cancel(id)
	tk := waitTaskStatus(t, svc, id, taskcenter.StatusCanceled)
	if tk.Message != "已取消" {
		t.Fatalf("取消消息不符: %q", tk.Message)
	}
}

func TestTaskImportRejectsBadURL(t *testing.T) {
	svc := NewTaskService(&fakeImportOps{})
	svc.pollInterval = time.Millisecond
	id := svc.StartImport("http://not-https")
	tk := waitTaskStatus(t, svc, id, taskcenter.StatusFailed)
	if !strings.Contains(tk.Err, "https://") {
		t.Fatalf("非法链接错误文案不符: %q", tk.Err)
	}
}

func TestTaskImportUnavailable(t *testing.T) {
	svc := NewTaskService(nil)
	svc.pollInterval = time.Millisecond
	id := svc.StartImport("https://music.kugou.com/playlist/1")
	tk := waitTaskStatus(t, svc, id, taskcenter.StatusFailed)
	if !strings.Contains(tk.Err, "未接入") {
		t.Fatalf("未接入服务应明确失败: %q", tk.Err)
	}
}
