package player

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"probe/domain"
)

// 这两条从 services 的队列测试迁来：它们需要访问 Queue 的随机内部状态，
// 而实现已收敛到 player，故与实现同包。

func TestQueueShuffleHistoryIsBounded(t *testing.T) {
	items := make([]domain.SearchSong, 0, 8)
	for i := 0; i < 8; i++ {
		items = append(items, domain.SearchSong{ID: string(rune('a' + i))})
	}
	q := NewQueue(items...)
	q.SetMode(PlayModeShuffle)
	q.SetRand(rand.New(rand.NewPCG(31, 32)))
	for i := 0; i < shuffleHistoryMax*3; i++ {
		if _, ok := q.Next(); !ok {
			t.Fatal("随机 Next 不应提前到头")
		}
	}
	q.mu.RLock()
	n := len(q.history)
	q.mu.RUnlock()
	if n > shuffleHistoryMax {
		t.Fatalf("历史长度 = %d，超过上限 %d", n, shuffleHistoryMax)
	}
}

func TestQueueMoveKeepsPlayedAndHistory(t *testing.T) {
	items := []domain.SearchSong{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}
	q := NewQueue(items...)
	q.SetMode(PlayModeShuffle)
	q.SetIndex(2) // c：played/history 都是 2
	if !q.Move([]int{0}, 3) {
		t.Fatal("Move 应返回 true")
	}
	if !q.played[1] || len(q.history) == 0 || q.history[len(q.history)-1] != 1 {
		t.Fatalf("随机已播集合/历史应随曲目重映射：played=%v history=%v", q.played, q.history)
	}
}

func modeSongs() []domain.SearchSong {
	return []domain.SearchSong{
		{ID: "0"}, {ID: "1"}, {ID: "2"}, {ID: "3"},
	}
}

// 默认模式必须是顺序播放，旧行为（不环绕）原样保留。
func TestQueueModeDefaultsToSequence(t *testing.T) {
	q := NewQueue(modeSongs()...)
	if got := q.Mode(); got != PlayModeSequence {
		t.Fatalf("默认模式 = %q, want %q", got, PlayModeSequence)
	}
	// 零值 Queue 也要能解释成顺序播放。
	var zero Queue
	if got := zero.Mode(); got != PlayModeSequence {
		t.Fatalf("零值 Queue 模式 = %q, want %q", got, PlayModeSequence)
	}
}

func TestNormalizePlayMode(t *testing.T) {
	cases := map[string]string{
		"sequence": PlayModeSequence,
		"loop":     PlayModeLoop,
		"single":   PlayModeSingle,
		"shuffle":  PlayModeShuffle,
		"":         PlayModeSequence,
		"LOOP":     PlayModeLoop,
		" loop ":   PlayModeLoop,
		"bogus":    PlayModeSequence,
		"random":   PlayModeSequence, // 不猜别名
	}
	for in, want := range cases {
		if got := NormalizePlayMode(in); got != want {
			t.Errorf("NormalizePlayMode(%q) = %q, want %q", in, got, want)
		}
	}
}

// 四种模式下的 Next/Prev/SetIndex 行为矩阵。
func TestQueueModeBehaviorMatrix(t *testing.T) {
	t.Run("sequence", func(t *testing.T) {
		q := NewQueue(modeSongs()...)
		if _, ok := q.Prev(); ok {
			t.Fatal("顺序模式首曲 Prev 应到头")
		}
		for _, want := range []string{"1", "2", "3"} {
			got, ok := q.Next()
			if !ok || got.ID != want {
				t.Fatalf("Next = %q ok=%v, want %q", got.ID, ok, want)
			}
		}
		if _, ok := q.Next(); ok {
			t.Fatal("顺序模式末曲 Next 应到头")
		}
		if q.Index() != 3 {
			t.Fatalf("到头后索引不应移动: %d", q.Index())
		}
	})

	t.Run("loop", func(t *testing.T) {
		q := NewQueue(modeSongs()...)
		q.SetMode(PlayModeLoop)
		if _, ok := q.Prev(); !ok || q.Index() != 3 {
			t.Fatalf("列表循环首曲 Prev 应回到末曲: index=%d", q.Index())
		}
		got, ok := q.Next()
		if !ok || got.ID != "0" || q.Index() != 0 {
			t.Fatalf("列表循环末曲 Next 应回到首曲: %q index=%d", got.ID, q.Index())
		}
		// 一路走到末曲再环绕。
		for i := 0; i < 3; i++ {
			q.Next()
		}
		if q.Index() != 3 {
			t.Fatalf("应停在末曲: %d", q.Index())
		}
		if _, ok := q.Next(); !ok || q.Index() != 0 {
			t.Fatalf("再次环绕失败: index=%d", q.Index())
		}
	})

	t.Run("single", func(t *testing.T) {
		q := NewQueue(modeSongs()...)
		q.SetMode(PlayModeSingle)
		if !q.SetIndex(2) {
			t.Fatal("SetIndex 应成功")
		}
		// 单曲循环：Next/Prev 都返回当前曲，索引不动。
		for i := 0; i < 3; i++ {
			got, ok := q.Next()
			if !ok || got.ID != "2" || q.Index() != 2 {
				t.Fatalf("单曲循环 Next = %q ok=%v index=%d", got.ID, ok, q.Index())
			}
			got, ok = q.Prev()
			if !ok || got.ID != "2" || q.Index() != 2 {
				t.Fatalf("单曲循环 Prev = %q ok=%v index=%d", got.ID, ok, q.Index())
			}
		}
	})

	t.Run("shuffle_covers_all_then_resets", func(t *testing.T) {
		q := NewQueue(modeSongs()...)
		q.SetMode(PlayModeShuffle)
		q.SetRand(rand.New(rand.NewPCG(1, 2)))

		seen := map[string]int{q.Items()[q.Index()].ID: 1}
		for i := 0; i < 3; i++ {
			got, ok := q.Next()
			if !ok {
				t.Fatalf("第 %d 次 Next 提前到头", i+1)
			}
			seen[got.ID]++
			if seen[got.ID] > 1 {
				t.Fatalf("一轮内重复播放 %q: %v", got.ID, seen)
			}
		}
		if len(seen) != 4 {
			t.Fatalf("一轮应覆盖全部 4 首: %v", seen)
		}
		// 全部播过：下一轮重置，且不能立刻重复刚播完的那首。
		last := q.Items()[q.Index()].ID
		got, ok := q.Next()
		if !ok {
			t.Fatal("重置后 Next 应继续")
		}
		if got.ID == last {
			t.Fatalf("重置后立刻重复了刚播完的 %q", last)
		}
	})

	t.Run("shuffle_prev_walks_history", func(t *testing.T) {
		q := NewQueue(modeSongs()...)
		q.SetMode(PlayModeShuffle)
		q.SetRand(rand.New(rand.NewPCG(7, 11)))

		start := q.Items()[q.Index()].ID
		first, _ := q.Next()
		second, _ := q.Next()
		got, ok := q.Prev()
		if !ok || got.ID != first.ID {
			t.Fatalf("Prev 应回到上一首 %q，实际 %q ok=%v", first.ID, got.ID, ok)
		}
		if q.Index() != indexOfSong(t, q, first.ID) {
			t.Fatalf("Prev 后索引与曲目不符: %d", q.Index())
		}
		_ = second
		// 退到头之后再退：顺序模式语义，返回 false。
		if got, ok := q.Prev(); !ok || got.ID != start {
			t.Fatalf("再 Prev 应回到起始曲 %q，实际 %q ok=%v", start, got.ID, ok)
		}
		if _, ok := q.Prev(); ok {
			t.Fatal("历史头再 Prev 应返回 false")
		}
	})

	t.Run("shuffle_setindex_avoids_immediate_repeat", func(t *testing.T) {
		q := NewQueue(modeSongs()...)
		q.SetMode(PlayModeShuffle)
		q.SetRand(rand.New(rand.NewPCG(3, 5)))
		if !q.SetIndex(2) {
			t.Fatal("SetIndex 应成功")
		}
		for i := 0; i < 3; i++ {
			got, ok := q.Next()
			if !ok {
				t.Fatalf("第 %d 次 Next 提前到头", i+1)
			}
			if got.ID == "2" {
				t.Fatal("SetIndex 跳过的曲目在一轮内不应再被随机到")
			}
		}
	})

	t.Run("shuffle_single_item_stops", func(t *testing.T) {
		q := NewQueue(modeSongs()[0])
		q.SetMode(PlayModeShuffle)
		if _, ok := q.Next(); ok {
			t.Fatal("单曲队列随机 Next 应返回 false（重播同一首是单曲循环的语义）")
		}
	})
}

// 固定种子必须可复现：同一队列、同一随机源，随机顺序一致。
func TestQueueShuffleDeterministicWithSeed(t *testing.T) {
	order := func(seed1, seed2 uint64) []string {
		q := NewQueue(modeSongs()...)
		q.SetMode(PlayModeShuffle)
		q.SetRand(rand.New(rand.NewPCG(seed1, seed2)))
		out := []string{q.Items()[q.Index()].ID}
		for i := 0; i < 8; i++ {
			song, ok := q.Next()
			if !ok {
				break
			}
			out = append(out, song.ID)
		}
		return out
	}
	a := order(42, 99)
	b := order(42, 99)
	if len(a) != len(b) {
		t.Fatalf("同种子长度不同: %v vs %v", a, b)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("同种子顺序不同: %v vs %v", a, b)
		}
	}
	// 不同种子应当给出不同的首轮顺序（极小概率相同，用 4 首歌的两个种子排除）。
	if c := order(1, 2); equalStrings(a[:4], c[:4]) {
		t.Fatalf("不同种子得到同一顺序，随机源可能没被用上: %v", a[:4])
	}
}

func TestQueueSetModeClearsShuffleState(t *testing.T) {
	q := NewQueue(modeSongs()...)
	q.SetMode(PlayModeShuffle)
	q.SetRand(rand.New(rand.NewPCG(9, 9)))
	q.Next()
	q.Next()
	q.SetMode(PlayModeSequence)
	// 换回随机：历史随模式切换清空，从头开始一轮（Prev 在历史不足时返回 false）。
	q.SetMode(PlayModeShuffle)
	if q.Mode() != PlayModeShuffle {
		t.Fatalf("模式 = %q", q.Mode())
	}
	if _, ok := q.Prev(); ok {
		t.Fatal("换回随机后历史应已清空，Prev 应返回 false")
	}
	// 新一轮仍应覆盖全部 4 首。
	seen := map[string]int{q.Items()[q.Index()].ID: 1}
	for i := 0; i < 3; i++ {
		got, ok := q.Next()
		if !ok {
			t.Fatalf("换回随机后第 %d 次 Next 提前到头", i+1)
		}
		seen[got.ID]++
	}
	if len(seen) != 4 {
		t.Fatalf("换回随机后新一轮应覆盖全部 4 首: %v", seen)
	}
}

func TestQueueSetModeNotifiesAndKeepsIndex(t *testing.T) {
	q := NewQueue(modeSongs()...)
	calls := 0
	q.OnChange(func() { calls++ })
	q.SetIndex(2)
	before := calls
	q.SetMode(PlayModeLoop)
	if calls != before+1 {
		t.Fatalf("SetMode 应触发一次回调: %d -> %d", before, calls)
	}
	if q.Index() != 2 {
		t.Fatalf("换模式不应移动索引: %d", q.Index())
	}
	// 相同模式不重复通知。
	before = calls
	q.SetMode(PlayModeLoop)
	if calls != before {
		t.Fatalf("相同模式不应触发回调: %d -> %d", before, calls)
	}
}

func indexOfSong(t *testing.T, q *Queue, id string) int {
	t.Helper()
	for i, s := range q.Items() {
		if s.ID == id {
			return i
		}
	}
	t.Fatalf("队列里没有 %q", id)
	return -1
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// 一轮播完重置后，Prev 仍能退回上一轮最后一首；历史长度有上限。
func TestQueueShuffleRoundResetKeepsPrev(t *testing.T) {
	q := NewQueue(modeSongs()...)
	q.SetMode(PlayModeShuffle)
	q.SetRand(rand.New(rand.NewPCG(21, 22)))

	last := ""
	for i := 0; i < 3; i++ {
		s, ok := q.Next()
		if !ok {
			t.Fatalf("第 %d 次 Next 提前到头", i+1)
		}
		last = s.ID
	}
	// 触发重置。
	if _, ok := q.Next(); !ok {
		t.Fatal("重置后 Next 应继续")
	}
	if got, ok := q.Prev(); !ok || got.ID != last {
		t.Fatalf("重置后 Prev 应退回上一轮最后一首 %q，实际 %q ok=%v", last, got.ID, ok)
	}
}

// 以下是共享实现的包内回归：覆盖 Append/InsertAfterNext/RemoveAt/Clear/
// Summaries 与 detached、循环/单曲边界，确保收敛后的单一实现仍全绿。

func TestQueueAppendReplaceSummaries(t *testing.T) {
	q := NewQueue()
	if q.Len() != 0 || q.Index() != -1 {
		t.Fatalf("空队列状态不符: len=%d index=%d", q.Len(), q.Index())
	}
	if cur, ok := q.Current(); ok {
		t.Fatalf("空队列 Current 应为 false: %+v", cur)
	}
	if q.Items() == nil {
		t.Fatal("空队列 Items 不应返回 nil")
	}
	q.Append(queueSongs("a")...)
	if q.Len() != 1 || q.Index() != 0 {
		t.Fatalf("空队列 Append 后应指向第 0 首: len=%d index=%d", q.Len(), q.Index())
	}
	q.Append(queueSongs("b", "c")...)
	if q.Len() != 3 || q.Index() != 0 {
		t.Fatalf("Append 不应移动当前索引: len=%d index=%d", q.Len(), q.Index())
	}
	if cur, ok := q.Current(); !ok || cur.ID != "a" {
		t.Fatalf("Current = %+v ok=%v, want a", cur, ok)
	}
	sums := q.Summaries()
	if len(sums) != 3 || sums[0].ID != "a" || sums[2].ID != "c" {
		t.Fatalf("Summaries = %+v", sums)
	}
	sums[0].ID = "changed"
	if q.Summaries()[0].ID != "a" {
		t.Fatal("改摘要副本影响了队列")
	}
	items := q.Items()
	items[0].Title = "changed"
	if q.Items()[0].Title == "changed" {
		t.Fatal("Items 应返回副本")
	}
	q.Replace(nil)
	if q.Len() != 0 || q.Index() != -1 {
		t.Fatalf("空 Replace 后索引应为 -1: len=%d index=%d", q.Len(), q.Index())
	}
}

func TestQueueInsertAfterNextVariants(t *testing.T) {
	// 空队列：等同 Append，当前曲是插入项。
	q := NewQueue()
	if !q.InsertAfterNext(queueSongs("x")...) {
		t.Fatal("空队列 InsertAfterNext 应返回 true")
	}
	if q.Len() != 1 || q.Index() != 0 {
		t.Fatalf("空队列插入后状态: len=%d index=%d", q.Len(), q.Index())
	}
	if _, ok := q.Next(); ok {
		t.Fatal("顺序模式单曲队列 Next 应到头")
	}
	if q.InsertAfterNext() {
		t.Fatal("空 InsertAfterNext 应返回 false")
	}

	// 常规插入与一次性强制下一首。
	q = NewQueue(queueSongs("a", "b", "c")...)
	q.SetIndex(0)
	if !q.InsertAfterNext(queueSongs("x", "y")...) {
		t.Fatal("InsertAfterNext 应返回 true")
	}
	if got := queueIDs(q); len(got) != 5 || got[1] != "x" || got[2] != "y" {
		t.Fatalf("插入顺序 %v", got)
	}
	for _, want := range []string{"x", "y", "b"} {
		got, ok := q.Next()
		if !ok || got.ID != want {
			t.Fatalf("Next = %+v ok=%v, want %s", got, ok, want)
		}
	}

	// detached：插在 index 指向的下一首之前。
	q = NewQueue(queueSongs("a", "b", "c")...)
	q.SetIndex(1)
	q.RemoveAt(1)
	q.InsertAfterNext(queueSongs("x")...)
	if got := queueIDs(q); len(got) != 3 || got[1] != "x" {
		t.Fatalf("detached 插入顺序 %v", got)
	}
	if got, ok := q.Next(); !ok || got.ID != "x" {
		t.Fatalf("detached 后强制下一首 = %+v ok=%v, want x", got, ok)
	}
}

func TestQueueRemoveAtVariants(t *testing.T) {
	// 非当前曲：索引跟随原曲目左移。
	q := NewQueue(queueSongs("a", "b", "c", "d")...)
	q.SetIndex(2)
	q.RemoveAt(0)
	if got := queueIDs(q); len(got) != 3 || got[1] != "c" {
		t.Fatalf("移除前项后顺序 %v", got)
	}
	if q.Index() != 1 || q.Detached() {
		t.Fatalf("索引应跟随 c: index=%d detached=%v", q.Index(), q.Detached())
	}
	// 当前曲：detached，Next 只消费一次不跳格。
	if !q.RemoveAt(1) {
		t.Fatal("移除当前曲失败")
	}
	if !q.Detached() || q.Index() != 1 {
		t.Fatalf("detached 后状态: index=%d detached=%v", q.Index(), q.Detached())
	}
	if got, ok := q.Next(); !ok || got.ID != "d" {
		t.Fatalf("detached Next = %+v ok=%v, want d", got, ok)
	}
	if q.Detached() {
		t.Fatal("消费 detached 后应恢复")
	}
	// 空队列 RemoveAt 越界。
	if q.RemoveAt(9) || q.RemoveAt(-1) {
		t.Fatal("越界 RemoveAt 应返回 false")
	}
	// 删到空：索引 -1。
	q2 := NewQueue(queueSongs("a")...)
	q2.RemoveAt(0)
	if q2.Len() != 0 || q2.Index() != -1 || q2.Detached() {
		t.Fatalf("删空后状态: len=%d index=%d detached=%v", q2.Len(), q2.Index(), q2.Detached())
	}
	// detached 在首曲时 Prev 到头。
	q3 := NewQueue(queueSongs("a", "b")...)
	q3.RemoveAt(0)
	if _, ok := q3.Prev(); ok {
		t.Fatal("detached 首曲 Prev 应返回 false")
	}
}

func TestQueueLoopAndSingleBounds(t *testing.T) {
	q := NewQueue(queueSongs("a", "b")...)
	q.SetMode(PlayModeLoop)
	if _, ok := q.Prev(); !ok || q.Index() != 1 {
		t.Fatalf("列表循环首曲 Prev 应回到末曲: index=%d", q.Index())
	}
	if _, ok := q.Next(); !ok || q.Index() != 0 {
		t.Fatalf("列表循环末曲 Next 应回到首曲: index=%d", q.Index())
	}

	q.SetMode(PlayModeSingle)
	if got, ok := q.Next(); !ok || got.ID != "a" || q.Index() != 0 {
		t.Fatalf("单曲循环 Next = %+v ok=%v index=%d", got, ok, q.Index())
	}
	if got, ok := q.Prev(); !ok || got.ID != "a" || q.Index() != 0 {
		t.Fatalf("单曲循环 Prev = %+v ok=%v index=%d", got, ok, q.Index())
	}
}

func TestQueueClearNotifiesOnce(t *testing.T) {
	q := NewQueue(queueSongs("a", "b")...)
	calls := 0
	q.OnChange(func() { calls++ })
	q.Clear()
	if q.Len() != 0 || q.Index() != -1 || q.Detached() {
		t.Fatalf("Clear 后状态: len=%d index=%d detached=%v", q.Len(), q.Index(), q.Detached())
	}
	if calls != 1 {
		t.Fatalf("非空 Clear 应通知一次: %d", calls)
	}
	q.Clear()
	if calls != 1 {
		t.Fatalf("空 Clear 不应再通知: %d", calls)
	}
	q.OnChange(nil)
	if err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		q.Clear()
		return nil
	}(); err != nil {
		t.Fatalf("nil 回调下 Clear 不应 panic: %v", err)
	}
}

func TestQueueSetRandNilRestoresDefault(t *testing.T) {
	q := NewQueue(modeSongs()...)
	q.SetMode(PlayModeShuffle)
	q.SetRand(nil)
	q.SetRand(rand.New(rand.NewPCG(1, 1)))
	q.SetRand(nil)
	if _, ok := q.Next(); !ok {
		t.Fatal("恢复默认随机源后 Next 应可用")
	}
}

func queueSongs(ids ...string) []domain.SearchSong {
	out := make([]domain.SearchSong, 0, len(ids))
	for _, id := range ids {
		out = append(out, domain.SearchSong{SongSummary: domain.SongSummary{ID: id, Title: "歌" + id}})
	}
	return out
}

func queueIDs(q *Queue) []string {
	items := q.Items()
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.ID
	}
	return out
}
