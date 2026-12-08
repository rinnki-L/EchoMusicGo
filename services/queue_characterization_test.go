package services

import (
	"math/rand/v2"
	"testing"
)

// 本文件是队列收敛前的特征测试（characterization）：只钉住现行外部可见
// 行为，不描述理想行为。重构前后必须同样通过，任一失败都说明行为被改了。

// 随机模式的不变式（不依赖具体种子序列）：一轮内不重复；一轮覆盖全部曲目；
// 轮与轮之间不连续重复刚播完的那首；固定种子可复现。
func TestQueueCharacterizationShuffleInvariants(t *testing.T) {
	const n = 5
	ids := []string{"a", "b", "c", "d", "e"}
	order := func(seed1, seed2 uint64) []string {
		q := NewQueue(queueSongs(ids...)...)
		q.SetMode(PlayModeShuffle)
		q.SetRand(rand.New(rand.NewPCG(seed1, seed2)))
		cur, ok := q.Current()
		if !ok {
			t.Fatal("随机模式当前曲目缺失")
		}
		out := []string{cur.ID}
		for i := 0; i < 3*n-1; i++ {
			got, ok := q.Next()
			if !ok {
				t.Fatalf("第 %d 次 Next 提前到头", i+1)
			}
			out = append(out, got.ID)
		}
		return out
	}

	a := order(101, 202)
	b := order(101, 202)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("同种子顺序不同: %v vs %v", a, b)
		}
	}

	// 逐段检查不变式：每轮是一组 n 首不重复曲目，跨轮不连续重复。
	inRound := map[string]bool{a[0]: true}
	prev := a[0]
	for i := 1; i < len(a); i++ {
		id := a[i]
		if inRound[id] {
			if len(inRound) != n {
				t.Fatalf("一轮未播完就重复 %q: round=%v order=%v", id, inRound, a)
			}
			inRound = map[string]bool{id: true}
		} else {
			inRound[id] = true
		}
		if id == prev {
			t.Fatalf("连续重复刚播完的 %q: %v", id, a)
		}
		prev = id
	}
	if len(inRound) != n {
		t.Fatalf("末尾一轮未覆盖全部 %d 首: %v", n, inRound)
	}
}

// InsertAfterNext 在空队列上等价于 Append：落到第 0 首成为当前曲；
// 顺序模式下单曲队列的 Next 到头（与 Append 后一致）。
func TestQueueCharacterizationInsertAfterNextIntoEmpty(t *testing.T) {
	q := NewQueue()
	if !q.InsertAfterNext(queueSongs("x")...) {
		t.Fatal("空队列 InsertAfterNext 应返回 true")
	}
	if q.Len() != 1 || q.Index() != 0 {
		t.Fatalf("空队列插入后状态不符: len=%d index=%d", q.Len(), q.Index())
	}
	if cur, ok := q.Current(); !ok || cur.ID != "x" {
		t.Fatalf("空队列插入后 Current = %+v ok=%v, want x", cur, ok)
	}
	if _, ok := q.Next(); ok {
		t.Fatal("顺序模式单曲队列 Next 应到头（现行行为，不在此顺手改）")
	}
}

// Summaries 逐首抽 SongSummary，且返回值与队列内部隔离（改副本不影响队列）。
func TestQueueCharacterizationSummaries(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c")...)
	sums := q.Summaries()
	if len(sums) != 3 {
		t.Fatalf("摘要数量 = %d, want 3", len(sums))
	}
	for i, want := range []string{"a", "b", "c"} {
		if sums[i].ID != want {
			t.Fatalf("第 %d 项摘要 ID = %q, want %q", i, sums[i].ID, want)
		}
	}
	sums[0].ID = "changed"
	if got := q.Summaries()[0].ID; got != "a" {
		t.Fatalf("改摘要副本影响了队列: %q", got)
	}
}

// 恢复往返：队列顺序、当前索引、播放模式与随机状态落盘后能原样恢复。
func TestQueueCharacterizationRestoreRoundTrip(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)

	s := NewPlayback(st, lib, nil, &fakePlayer{})
	q := s.Queue()
	q.Replace(queueSongs("a", "b", "c", "d"))
	q.SetMode(PlayModeShuffle)
	q.SetRand(rand.New(rand.NewPCG(7, 9)))
	if _, ok := q.Next(); !ok {
		t.Fatal("恢复前 Next 失败")
	}
	wantIDs := queueIDs(q)
	wantIndex := q.Index()
	wantMode := q.Mode()
	s.SaveState()

	restored := NewPlayback(st, lib, nil, &fakePlayer{})
	restored.Restore()
	rq := restored.Queue()
	if got := queueIDs(rq); len(got) != len(wantIDs) {
		t.Fatalf("恢复队列长度 = %d, want %d (%v vs %v)", len(got), len(wantIDs), got, wantIDs)
	} else {
		for i := range wantIDs {
			if got[i] != wantIDs[i] {
				t.Fatalf("恢复队列顺序 %v, want %v", got, wantIDs)
			}
		}
	}
	if rq.Index() != wantIndex {
		t.Fatalf("恢复索引 = %d, want %d", rq.Index(), wantIndex)
	}
	if rq.Mode() != wantMode {
		t.Fatalf("恢复模式 = %q, want %q", rq.Mode(), wantMode)
	}
}

// 删除当前曲后的推进是外部可见行为：audio 不中断，detached 后 Next 落到下一首。
func TestQueueCharacterizationRemoveCurrentAdvances(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c")...)
	q.SetIndex(1) // b
	if !q.RemoveAt(1) {
		t.Fatal("RemoveAt 应成功")
	}
	if !q.Detached() || q.Index() != 1 {
		t.Fatalf("移出当前曲后 detached=%v index=%d, want true/1", q.Detached(), q.Index())
	}
	got, ok := q.Next()
	if !ok || got.ID != "c" {
		t.Fatalf("detached 后 Next = %+v ok=%v, want c", got, ok)
	}
	if q.Detached() {
		t.Fatal("消费 detached 后应恢复非 detached")
	}
}

// 空队列 Clear 不触发多余通知；非空 Clear 清空并归零索引。
func TestQueueCharacterizationClear(t *testing.T) {
	q := NewQueue(queueSongs("a", "b")...)
	calls := 0
	q.OnChange(func() { calls++ })
	q.Clear()
	if q.Len() != 0 || q.Index() != -1 || q.Detached() {
		t.Fatalf("Clear 后状态不符: len=%d index=%d detached=%v", q.Len(), q.Index(), q.Detached())
	}
	if calls != 1 {
		t.Fatalf("非空 Clear 应通知一次，实际 %d", calls)
	}
	q.Clear()
	if calls != 1 {
		t.Fatalf("空 Clear 不应再通知，实际 %d", calls)
	}
}
