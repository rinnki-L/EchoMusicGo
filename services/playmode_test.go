package services

import (
	"math/rand/v2"
	"testing"

	"probe/domain"
)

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
	if q.played != nil || q.history != nil {
		t.Fatalf("换模式应清空随机状态: played=%v history=%v", q.played, q.history)
	}
	// 换回随机：从头开始一轮，能再次随机到前面播过的曲目。
	q.SetMode(PlayModeShuffle)
	if q.Mode() != PlayModeShuffle {
		t.Fatalf("模式 = %q", q.Mode())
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
