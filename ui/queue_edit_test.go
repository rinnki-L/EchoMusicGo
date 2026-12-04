package ui

// 播放队列编辑的帧级测试：抽屉与 Now Playing 待播清单共用同一队列，
// 覆盖当前曲高亮/切歌不变、单曲移出、清空二次确认、拖动提交顺序与空态。

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/services"
)

func queueEditShell(ids ...string) (*Shell, *localQueue) {
	items := make([]domain.SearchSong, 0, len(ids))
	for _, id := range ids {
		items = append(items, song(id, "歌"+id))
	}
	q := newLocalQueue(items...)
	s := newTestShell(ShellDeps{Queue: q})
	s.queue.SetIndex(1)
	s.nowPlaying, _ = s.queue.Current()
	s.hasPlaying = true
	return s, q
}

func queueIDsOf(q *localQueue) []string {
	items := q.Items()
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.ID
	}
	return out
}

func assertQueueEditIDs(t *testing.T, q *localQueue, want ...string) {
	t.Helper()
	got := queueIDsOf(q)
	if len(got) != len(want) {
		t.Fatalf("队列顺序 %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("队列顺序 %v, want %v", got, want)
		}
	}
}

func TestQueueDrawerRemoveAndCurrentIndex(t *testing.T) {
	s, q := queueEditShell("a", "b", "c", "d")
	s.queueOpen = true
	tt := ui.NewTester(ShellView(s), 900, 700)
	tt.Frame()
	if !tt.HasText("播放队列 (4)") {
		t.Fatalf("抽屉标题不符：%q", tt.Texts())
	}

	// 移出当前曲之前的行：当前曲 b 与索引一起前移，不应跳播。
	if err := tt.Click("移出队列"); err != nil {
		t.Fatalf("点击移出队列失败: %v", err)
	}
	tt.Frame()
	assertQueueEditIDs(t, q, "b", "c", "d")
	if q.Index() != 0 || q.Detached() {
		t.Fatalf("移出前一首后索引应仍指向 b：index=%d detached=%v", q.Index(), q.Detached())
	}
	if s.nowPlaying.ID != "b" {
		t.Fatalf("移出非当前曲不应换曲，nowPlaying=%s", s.nowPlaying.ID)
	}

	// 移出当前曲：音频不中断，播放栏不被下一首覆盖；索引落到下一首。
	if err := tt.Click("移出队列"); err != nil {
		t.Fatalf("点击移出当前曲失败: %v", err)
	}
	tt.Frame()
	assertQueueEditIDs(t, q, "c", "d")
	if !q.Detached() || q.Index() != 0 {
		t.Fatalf("移出当前曲后应 detached 且索引指向 c：detached=%v index=%d", q.Detached(), q.Index())
	}
	if s.nowPlaying.ID != "b" {
		t.Fatalf("移出当前曲后播放栏不应提前变成下一首，nowPlaying=%s", s.nowPlaying.ID)
	}
	// 自动续播消费 detached 后，播放栏才对齐 c。
	if got, ok := q.Next(); !ok || got.ID != "c" {
		t.Fatalf("自动续播应为 c，实际 %+v ok=%v", got, ok)
	}
	tt.Frame()
	if s.nowPlaying.ID != "c" {
		t.Fatalf("消费 detached 后 nowPlaying 应为 c，实际 %s", s.nowPlaying.ID)
	}
}

func TestQueueDrawerClearNeedsConfirm(t *testing.T) {
	s, q := queueEditShell("a", "b", "c")
	s.queueOpen = true
	tt := ui.NewTester(ShellView(s), 900, 700)
	tt.Frame()

	if err := tt.Click("清空队列"); err != nil {
		t.Fatalf("点击清空队列失败: %v", err)
	}
	tt.Frame()
	if !s.queueClearConfirm || !tt.HasText("确认清空队列？") {
		t.Fatal("清空队列应先进入二次确认")
	}
	if q.Len() != 3 {
		t.Fatalf("确认前不应清空，实际 %d 首", q.Len())
	}
	if err := tt.Click("清空"); err != nil {
		t.Fatalf("点击确认清空失败: %v", err)
	}
	tt.Frame()
	if q.Len() != 0 || s.queueClearConfirm {
		t.Fatalf("确认后应清空：len=%d confirm=%v", q.Len(), s.queueClearConfirm)
	}
	if s.nowPlaying.ID != "b" {
		t.Fatalf("清空队列不应中断当前音频，nowPlaying=%s", s.nowPlaying.ID)
	}
	if !tt.HasText("队列为空") {
		t.Fatal("清空后应显示空态原因与下一步")
	}
	if tt.HasText("移出队列") || tt.HasText("清空队列") {
		t.Fatal("空队列不应再显示编辑动作")
	}
}

func TestQueueDrawerDragReorder(t *testing.T) {
	s, q := queueEditShell("a", "b", "c", "d")
	s.queueOpen = true
	tt := ui.NewTester(ShellView(s), 900, 700)
	tt.Frame()

	from, ok := tt.Find("1. 歌a  ·  歌手")
	if !ok {
		t.Fatal("找不到第 1 行")
	}
	to, ok := tt.Find("3. 歌c  ·  歌手")
	if !ok {
		t.Fatal("找不到第 3 行")
	}
	x := from.X + 30
	y := from.Y + from.H/2
	tt.Press(x, y)
	for k := 1; k <= 6; k++ {
		f := float32(k) / 6
		tt.Move(x, y+(to.Y+to.H-4-y)*f)
	}
	tt.Release(x, to.Y+to.H-4)
	tt.Frame()
	// 把 a 移到原第 3 行(c)之前：b,c,a,d；当前曲 b 跟随到索引 0。
	assertQueueEditIDs(t, q, "b", "c", "a", "d")
	if q.Index() != 0 {
		t.Fatalf("当前曲应跟随 b 到索引 0，实际 %d", q.Index())
	}
	if s.nowPlaying.ID != "b" {
		t.Fatalf("拖动排序不应切歌，nowPlaying=%s", s.nowPlaying.ID)
	}
	if got, ok := q.Next(); !ok || got.ID != "c" {
		t.Fatalf("重排后下一首应为 c，实际 %+v ok=%v", got, ok)
	}
}

func TestNowPlayingQueuePaneSharesEdits(t *testing.T) {
	s, q := queueEditShell("a", "b", "c")
	s.npOpen = true
	s.npTab = npTabQueue
	s.motionLevel = motionOff
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("待播清单 · 3") {
		t.Fatalf("待播清单标题不符：%q", tt.Texts())
	}

	if err := tt.Click("移出队列"); err != nil {
		t.Fatalf("待播清单点击移出失败: %v", err)
	}
	tt.Frame()
	assertQueueEditIDs(t, q, "b", "c")
	if q.Index() != 0 || s.nowPlaying.ID != "b" {
		t.Fatalf("两处共用队列状态不符：index=%d now=%s", q.Index(), s.nowPlaying.ID)
	}

	if err := tt.Click("清空队列"); err != nil {
		t.Fatalf("待播清单点击清空失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("确认清空队列？") {
		t.Fatal("待播清单应显示同一套清空确认")
	}
	if err := tt.Click("清空"); err != nil {
		t.Fatalf("待播清单确认清空失败: %v", err)
	}
	tt.Frame()
	if q.Len() != 0 || !tt.HasText("队列为空") {
		t.Fatal("待播清单应显示空态")
	}
}

func TestNowPlayingQueueDragReorder(t *testing.T) {
	s, q := queueEditShell("a", "b", "c")
	s.npOpen = true
	s.npTab = npTabQueue
	s.motionLevel = motionOff
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()

	if s.npQueueList.Reorder == nil {
		t.Fatal("待播清单列表没有挂上拖动排序")
	}
	from, ok := tt.Find("1. 歌a  ·  歌手")
	if !ok {
		t.Fatal("待播清单找不到第 1 行")
	}
	to, ok := tt.Find("3. 歌c  ·  歌手")
	if !ok {
		t.Fatal("待播清单找不到第 3 行")
	}
	x := from.X + 30
	y := from.Y + from.H/2
	tt.Press(x, y)
	for k := 1; k <= 6; k++ {
		f := float32(k) / 6
		tt.Move(x, y+(to.Y+to.H-4-y)*f)
	}
	tt.Release(x, to.Y+to.H-4)
	tt.Frame()
	assertQueueEditIDs(t, q, "b", "c", "a")
	if q.Index() != 0 {
		t.Fatalf("当前曲 b 应仍在索引 0，实际 %d", q.Index())
	}
}

// TestLocalQueueMatchesServiceQueue 用同一串编辑动作对比两套实现：
// 界面默认的 localQueue 与生产注入的 services.Queue 必须语义一致。
func TestLocalQueueMatchesServiceQueue(t *testing.T) {
	newItems := func() []domain.SearchSong {
		return []domain.SearchSong{
			song("a", "歌a"), song("b", "歌b"), song("c", "歌c"), song("d", "歌d"),
		}
	}
	snap := func(q Queue) string {
		next, _ := q.Next()
		return fmt.Sprintf("items=%v index=%d detached=%v next=%s",
			q.Items(), q.Index(), q.Detached(), next.ID)
	}
	run := func(q Queue) []string {
		var got []string
		q.SetIndex(1)
		q.InsertAfterNext(song("x", "歌x"))
		got = append(got, snap(q))
		q.RemoveAt(1) // 移出 x（当前 next 目标之前）
		got = append(got, snap(q))
		q.RemoveAt(q.Index()) // 移出当前曲
		got = append(got, snap(q))
		q.Move([]int{0}, 2)
		got = append(got, snap(q))
		q.Clear()
		got = append(got, snap(q))
		return got
	}
	local := run(newLocalQueue(newItems()...))
	prod := run(services.NewQueue(newItems()...))
	if len(local) != len(prod) {
		t.Fatalf("快照数量不符: %v vs %v", local, prod)
	}
	for i := range local {
		if local[i] != prod[i] {
			t.Fatalf("第 %d 步不一致：\n local=%s\n prod =%s", i+1, local[i], prod[i])
		}
	}
}

func TestQueuePanelsShareLiveOrder(t *testing.T) {
	s, q := queueEditShell("a", "b", "c")
	s.queueOpen = true
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("移出队列"); err != nil {
		t.Fatalf("抽屉移出失败: %v", err)
	}
	tt.Frame()
	assertQueueEditIDs(t, q, "b", "c")

	// 同一帧状态切到待播清单：不应出现旧顺序或旧数量。
	s.queueOpen = false
	s.npOpen = true
	s.npTab = npTabQueue
	tt.Frame()
	if !tt.HasText("待播清单 · 2") {
		t.Fatalf("待播清单应读到最新队列：%q", tt.Texts())
	}
	if tt.HasText("1. 歌a  ·  歌手") {
		t.Fatal("待播清单不应显示已移出的旧曲")
	}
}
