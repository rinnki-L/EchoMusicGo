package services

// 播放编排：播放队列 + 音质决策 + 取址映射 + 播放历史。
//
// 依赖方向：services → api/playback + player + store。本文件不 import ui，
// 也不调用 player 包中 S1 并行开发的新接口（SetNext/Preload）；自动续播的
// 接线留给主代理（见 Play 的 TODO）。

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"probe/api/playback"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/player"
	"probe/store"
)

// 播放模式取值。故意用无类型字符串常量而不是命名类型：ui 不 import services
// （依赖方向），两边靠同一组字符串值对齐，与 Quality（store 存字符串、
// services/ui 各自解释）的做法一致。
const (
	// PlayModeSequence 顺序播放：到队尾/队首停止（默认，= 引入模式前的旧行为）。
	PlayModeSequence = "sequence"
	// PlayModeLoop 列表循环：到队尾回到第 0 首，到队首回到末曲。
	PlayModeLoop = "loop"
	// PlayModeSingle 单曲循环：Next/Prev 都返回当前曲，由调用方重播同一首。
	PlayModeSingle = "single"
	// PlayModeShuffle 随机播放：从未播集合里取，全部播过后重置。
	PlayModeShuffle = "shuffle"
)

// NormalizePlayMode 把偏好/界面传来的模式收敛到四种取值；空串与未知值
// 一律回落到 sequence（旧行为），坏配置不该让播放不可用。
func NormalizePlayMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case PlayModeLoop:
		return PlayModeLoop
	case PlayModeSingle:
		return PlayModeSingle
	case PlayModeShuffle:
		return PlayModeShuffle
	default:
		return PlayModeSequence
	}
}

// Queue 播放队列条目用 domain.SearchSong：搜索与歌单曲目都能落到这个形态
// （domain.SongSummary 用 SongFromSummary 转换）。索引 -1 表示空队列。
//
// 播放模式（mode）决定 Next/Prev 在边界上的行为；随机模式另记已播集合
// played 与播放历史 history（history 供 Prev 回退）。
type Queue struct {
	mu       sync.RWMutex
	items    []domain.SearchSong
	index    int
	mode     string
	randN    func(int) int // 随机源；SetRand 注入固定种子，默认全局 rand.IntN
	played   map[int]bool  // 随机模式本轮已播索引
	history  []int         // 随机模式已播顺序（Prev 用）
	onChange func()

	// detached 表示当前音频已不在 items 里：用户移出了正在播放的曲目，
	// 但音频继续播到结束。此时 index 指向「下一首」目标（没有则 -1），
	// Current 返回的是下一首；界面用 Detached 判断不要把播放栏改成下一首。
	detached bool
	// hasForceNext/forceNext 是一次性「下一首播放」：用户把歌曲插到当前曲之后，
	// 下一次 Next 优先返回它（随机/单曲循环也覆盖），消费后恢复原模式。
	hasForceNext bool
	forceNext    int
}

// NewQueue 创建队列；传空时当前索引为 -1。
func NewQueue(items ...domain.SearchSong) *Queue {
	q := &Queue{index: -1, mode: PlayModeSequence, randN: rand.IntN}
	q.Replace(items)
	return q
}

// Mode 返回当前播放模式（零值 Queue 视作顺序播放）。
func (q *Queue) Mode() string {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.mode == "" {
		return PlayModeSequence
	}
	return q.mode
}

// SetMode 切换播放模式；未知值收敛成顺序播放。切换会清空随机模式的
// 已播集合与历史（换模式即重新开始一轮），切进随机模式时把当前曲记为
// 已播，避免紧接着又随机回它。
func (q *Queue) SetMode(mode string) {
	mode = NormalizePlayMode(mode)
	q.mu.Lock()
	if q.mode == mode {
		q.mu.Unlock()
		return
	}
	q.mode = mode
	q.played = nil
	q.history = nil
	q.hasForceNext = false
	q.forceNext = -1
	q.remember()
	q.mu.Unlock()
	q.notify()
}

// SetRand 注入随机源（测试用固定种子复现随机顺序）；nil 恢复全局随机。
// 调用方持有 *rand.Rand 时不要并发使用——Queue 在锁内调用它。
func (q *Queue) SetRand(r *rand.Rand) {
	q.mu.Lock()
	if r == nil {
		q.randN = rand.IntN
	} else {
		q.randN = r.IntN
	}
	q.mu.Unlock()
}

// Len 返回队列长度。
func (q *Queue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return len(q.items)
}

// Index 返回当前曲目索引（空队列为 -1）。
func (q *Queue) Index() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.index
}

// Current 返回当前曲目。
func (q *Queue) Current() (domain.SearchSong, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.index < 0 || q.index >= len(q.items) {
		return domain.SearchSong{}, false
	}
	return q.items[q.index], true
}

// Next 前进一首，行为由播放模式决定：
//   - 顺序：末曲不环绕，返回 false；
//   - 列表循环：末曲回到第 0 首；
//   - 单曲循环：返回当前曲（调用方重播同一首）；
//   - 随机：从本轮未播集合里取，全部播过后重置（只剩当前曲时不重复返回它）。
func (q *Queue) Next() (domain.SearchSong, bool) {
	q.mu.Lock()
	n := len(q.items)
	if n == 0 || q.index < 0 || q.index >= n {
		q.detached = false
		q.mu.Unlock()
		return domain.SearchSong{}, false
	}
	// 一次性「下一首播放」优先于播放模式：随机/单曲循环也被覆盖一次。
	if q.hasForceNext {
		target := q.forceNext
		q.hasForceNext = false
		q.forceNext = -1
		if target >= 0 && target < n {
			q.index = target
			q.detached = false
			q.remember()
			item := q.items[q.index]
			q.mu.Unlock()
			q.notify()
			return item, true
		}
	}
	// 当前曲已被移出队列：index 已指向下一首，这一次只返回它、不再前进，
	// 否则自动续播会跳掉刚落到的那首。
	if q.detached {
		q.detached = false
		item := q.items[q.index]
		q.remember()
		q.mu.Unlock()
		q.notify()
		return item, true
	}
	mode := q.mode
	if mode == "" {
		mode = PlayModeSequence
	}
	switch mode {
	case PlayModeLoop:
		q.index = (q.index + 1) % n
		q.remember()
	case PlayModeSingle:
		// 索引不动，返回当前曲；main.go 的 SetNext 回调据此重播同一首。
	case PlayModeShuffle:
		next, ok := q.pickShuffleLocked()
		if !ok {
			q.mu.Unlock()
			return domain.SearchSong{}, false
		}
		q.index = next
	default:
		if q.index+1 >= n {
			q.mu.Unlock()
			return domain.SearchSong{}, false
		}
		q.index++
		q.remember()
	}
	item := q.items[q.index]
	q.mu.Unlock()
	q.notify()
	return item, true
}

// Prev 后退一首，行为由播放模式决定：
//   - 顺序：首曲不环绕，返回 false；
//   - 列表循环：首曲回到末曲；
//   - 单曲循环：返回当前曲；
//   - 随机：沿本轮实际播放顺序回退，回到头再退按「已播集合为空」处理（返回 false）。
func (q *Queue) Prev() (domain.SearchSong, bool) {
	q.mu.Lock()
	n := len(q.items)
	if n == 0 || q.index < 0 || q.index >= n {
		q.detached = false
		q.mu.Unlock()
		return domain.SearchSong{}, false
	}
	// 手动上一首放弃尚未消费的一次性「下一首播放」。
	q.hasForceNext = false
	q.forceNext = -1
	if q.detached {
		// index 指向被移出当前曲的下一首；上一首是它前一项（没有就停）。
		if q.index <= 0 {
			q.mu.Unlock()
			return domain.SearchSong{}, false
		}
		q.detached = false
		q.index--
		item := q.items[q.index]
		q.remember()
		q.mu.Unlock()
		q.notify()
		return item, true
	}
	mode := q.mode
	if mode == "" {
		mode = PlayModeSequence
	}
	switch mode {
	case PlayModeLoop:
		q.index = (q.index - 1 + n) % n
	case PlayModeSingle:
		// 与 Next 同语义：停在当前曲。
	case PlayModeShuffle:
		if !q.stepShuffleBackLocked() {
			q.mu.Unlock()
			return domain.SearchSong{}, false
		}
	default:
		if q.index <= 0 {
			q.mu.Unlock()
			return domain.SearchSong{}, false
		}
		q.index--
	}
	item := q.items[q.index]
	q.mu.Unlock()
	q.notify()
	return item, true
}

// SetIndex 跳到指定位置；越界返回 false。随机模式下把目标记为已播并
// 追加进历史，这样随后的 Next 不会立刻重复它、Prev 能回到跳转前的位置。
func (q *Queue) SetIndex(i int) bool {
	q.mu.Lock()
	if i < 0 || i >= len(q.items) {
		q.mu.Unlock()
		return false
	}
	q.index = i
	q.detached = false
	q.hasForceNext = false
	q.forceNext = -1
	q.remember()
	q.mu.Unlock()
	q.notify()
	return true
}

// Detached 报告当前音频是否已不在队列里（移出当前曲后继续播到结束）。
func (q *Queue) Detached() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.detached
}

// remember 在当前索引上记账（调用方持锁）。只有随机模式需要，其余模式
// 是空操作，避免给顺序/循环模式留无用的历史。空队列（索引 -1）不记账。
func (q *Queue) remember() {
	if q.mode != PlayModeShuffle {
		return
	}
	if q.index < 0 || q.index >= len(q.items) {
		return
	}
	if q.played == nil {
		q.played = make(map[int]bool, len(q.items))
	}
	q.played[q.index] = true
	q.pushHistory(q.index)
}

// shuffleHistoryMax 限制随机模式的历史长度：长会话里无限追加没有意义，
// 只需要能往回退若干首。超出时丢最旧的。
const shuffleHistoryMax = 256

// pushHistory 追加一条随机播放历史并裁掉过旧的部分（调用方持锁）。
func (q *Queue) pushHistory(idx int) {
	q.history = append(q.history, idx)
	if len(q.history) > shuffleHistoryMax {
		q.history = append(q.history[:0], q.history[len(q.history)-shuffleHistoryMax:]...)
	}
}

// pickShuffleLocked 从本轮未播集合里随机取一个并记为已播（调用方持锁）。
// 全部播过时重置：清空集合，只把当前曲重新排除，避免「重置后立刻重复
// 刚播完的那首」。队列只有一首时返回 false——连续自动续播同一首没有
// 意义，让上层停下（单曲循环才是重播同一首的语义）。
func (q *Queue) pickShuffleLocked() (int, bool) {
	n := len(q.items)
	if n <= 1 {
		return 0, false
	}
	if q.played == nil {
		q.played = make(map[int]bool, n)
	}
	candidates := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if !q.played[i] && i != q.index {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		// 本轮播完：重置。把当前曲记为新一轮的「已播」起点，避免
		// 刚播完的那首立刻又被随机到。
		clear(q.played)
		q.played[q.index] = true
		for i := 0; i < n; i++ {
			if i != q.index {
				candidates = append(candidates, i)
			}
		}
		if len(candidates) == 0 {
			return 0, false
		}
		// 历史保留当前曲作为起点，Prev 仍能退回上一轮最后一首。
		q.history = append(q.history[:0], q.index)
	}
	pick := 0
	if q.randN != nil {
		pick = q.randN(len(candidates))
	}
	if pick < 0 || pick >= len(candidates) {
		pick = 0
	}
	next := candidates[pick]
	q.played[next] = true
	q.pushHistory(next)
	return next, true
}

// stepShuffleBackLocked 沿本轮播放历史回退一步（调用方持锁）。
func (q *Queue) stepShuffleBackLocked() bool {
	if len(q.history) < 2 {
		return false
	}
	q.history = q.history[:len(q.history)-1]
	prev := q.history[len(q.history)-1]
	if prev < 0 || prev >= len(q.items) {
		return false
	}
	q.index = prev
	return true
}

// Items 返回队列副本（空队列返回空 slice 而非 nil），调用方改动不影响内部状态。
func (q *Queue) Items() []domain.SearchSong {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := make([]domain.SearchSong, len(q.items))
	copy(out, q.items)
	return out
}

// Summaries 一次性拷贝出队列歌曲摘要（存档用）。相比 Items() 全量拷贝
// []SearchSong 再逐首抽 SongSummary，这里在锁内直接产出目标切片，只复制一次。
func (q *Queue) Summaries() []domain.SongSummary {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := make([]domain.SongSummary, len(q.items))
	for i := range q.items {
		out[i] = q.items[i].SongSummary
	}
	return out
}

// Append 追加曲目；空队列追加后当前索引指向第一首。随机模式的已播集合
// 不清空（新追加的曲目自然属于未播集合）。
func (q *Queue) Append(items ...domain.SearchSong) {
	if len(items) == 0 {
		return
	}
	q.mu.Lock()
	wasEmpty := len(q.items) == 0
	q.items = append(q.items, items...)
	if wasEmpty {
		q.index = 0
		q.detached = false
		q.remember()
	}
	q.mu.Unlock()
	q.notify()
}

// InsertAfterNext 把歌曲插到「下一首」位置，并把它设为一次性的下一首：
//   - 顺序/列表循环：插在当前曲之后，自然成为下一首；
//   - 单曲循环/随机：下一次 Next 强制返回它一次，随后恢复原模式；
//   - 当前曲已被移出（detached）：插在 index 指向的下一首之前。
//
// 空队列时等同于 Append（当前索引指向第一首）。返回是否插入。
func (q *Queue) InsertAfterNext(items ...domain.SearchSong) bool {
	if len(items) == 0 {
		return false
	}
	q.mu.Lock()
	if len(q.items) == 0 {
		q.items = append([]domain.SearchSong(nil), items...)
		q.index = 0
		q.detached = false
		q.hasForceNext = false
		q.forceNext = -1
		q.played = nil
		q.history = nil
		q.mu.Unlock()
		q.notify()
		return true
	}
	at := q.index + 1
	if q.detached && q.index >= 0 {
		at = q.index
	}
	if q.index < 0 {
		at = 0
	}
	if at < 0 {
		at = 0
	}
	if at > len(q.items) {
		at = len(q.items)
	}
	q.insertLocked(at, items)
	q.hasForceNext = true
	q.forceNext = at
	q.mu.Unlock()
	q.notify()
	return true
}

// RemoveAt 移出第 i 首。语义：
//   - 非当前曲：当前曲与索引跟着原曲目修正；
//   - 当前曲：音频不中断，detached=true，index 指向下一首（没有则 -1），
//     下一次 Next 返回下一首但不跳格；队列清空时 index=-1。
func (q *Queue) RemoveAt(i int) bool {
	q.mu.Lock()
	if i < 0 || i >= len(q.items) {
		q.mu.Unlock()
		return false
	}
	oldIndex := q.index
	wasDetached := q.detached
	q.items = append(q.items[:i], q.items[i+1:]...)
	q.shiftForRemoveLocked(i)
	n := len(q.items)
	switch {
	case n == 0:
		q.index = -1
		q.detached = false
		q.hasForceNext = false
		q.forceNext = -1
		q.played = nil
		q.history = nil
	case wasDetached && i == oldIndex:
		// 被移出的是「下一首」目标：新目标落到同一位置（没有则 -1），
		// 当前音频仍然脱离队列。
		if i < n {
			q.index = i
		} else {
			q.index = -1
		}
	case !wasDetached && i == oldIndex:
		// 被移出的是正在播放的曲目：音频继续，索引指向下一首（没有则 -1）。
		q.detached = true
		if i < n {
			q.index = i
		} else {
			q.index = -1
		}
	case oldIndex > i:
		q.index = oldIndex - 1
	}
	q.mu.Unlock()
	q.notify()
	return true
}

// Move 按 ListState.Reorder 的语义重排：把 rows 移到 to 之前（to=len 表示
// 末尾）。当前索引、一次性下一首、随机已播集合与历史都跟随原曲目移动，
// 不因重排切歌。返回顺序是否真的变化。
func (q *Queue) Move(rows []int, to int) bool {
	q.mu.Lock()
	order, oldToNew, changed := queueMoveOrder(len(q.items), rows, to)
	if !changed {
		q.mu.Unlock()
		return false
	}
	oldItems := q.items
	next := make([]domain.SearchSong, len(order))
	for newPos, old := range order {
		next[newPos] = oldItems[old]
	}
	q.items = next
	if q.index >= 0 && q.index < len(oldToNew) {
		q.index = oldToNew[q.index]
	}
	if q.hasForceNext && q.forceNext >= 0 && q.forceNext < len(oldToNew) {
		q.forceNext = oldToNew[q.forceNext]
	}
	if q.played != nil {
		remapped := make(map[int]bool, len(q.played))
		for old, played := range q.played {
			if old >= 0 && old < len(oldToNew) && played {
				remapped[oldToNew[old]] = true
			}
		}
		q.played = remapped
	}
	for i := range q.history {
		old := q.history[i]
		if old >= 0 && old < len(oldToNew) {
			q.history[i] = oldToNew[old]
		}
	}
	q.mu.Unlock()
	q.notify()
	return true
}

// Clear 清空队列：音频不中断，之后自动续播因队列为空而停止。
func (q *Queue) Clear() {
	q.mu.Lock()
	empty := len(q.items) == 0
	q.items = nil
	q.index = -1
	q.detached = false
	q.hasForceNext = false
	q.forceNext = -1
	q.played = nil
	q.history = nil
	q.mu.Unlock()
	if !empty {
		q.notify()
	}
}

// Replace 整体替换队列并把当前索引重置到第一首（空队列为 -1）。
// 随机模式的已播集合与历史随之清空：换了一批曲目就是新的一轮。
// 这里不调用 remember：随机播放是「播了才算播过」，启动时把第 0 首记为
// 已播会让第一轮少一首（用户可能直接点了别的行）。
func (q *Queue) Replace(items []domain.SearchSong) {
	q.mu.Lock()
	q.items = append([]domain.SearchSong(nil), items...)
	if len(q.items) == 0 {
		q.index = -1
	} else {
		q.index = 0
	}
	q.played = nil
	q.history = nil
	q.detached = false
	q.hasForceNext = false
	q.forceNext = -1
	q.mu.Unlock()
	q.notify()
}

// insertLocked 在 at 处插入 items，并同步平移当前索引、随机已播集合、历史与
// 一次性下一首（调用方持锁）。
func (q *Queue) insertLocked(at int, items []domain.SearchSong) {
	n := len(items)
	tail := append([]domain.SearchSong(nil), q.items[at:]...)
	q.items = append(q.items[:at], items...)
	q.items = append(q.items, tail...)
	if q.index >= at {
		q.index += n
	}
	if len(q.played) > 0 {
		shifted := make(map[int]bool, len(q.played))
		for idx, played := range q.played {
			if idx >= at {
				idx += n
			}
			shifted[idx] = played
		}
		q.played = shifted
	}
	for i := range q.history {
		if q.history[i] >= at {
			q.history[i] += n
		}
	}
	if q.hasForceNext && q.forceNext >= at {
		q.forceNext += n
	}
}

// shiftForRemoveLocked 在删掉 at 之后修正随机已播集合、历史与一次性下一首
// （调用方持锁；当前索引由 RemoveAt 按语义单独处理）。
func (q *Queue) shiftForRemoveLocked(at int) {
	if len(q.played) > 0 {
		shifted := make(map[int]bool, len(q.played))
		for idx, played := range q.played {
			switch {
			case idx == at:
				continue
			case idx > at:
				shifted[idx-1] = played
			default:
				shifted[idx] = played
			}
		}
		q.played = shifted
	}
	if len(q.history) > 0 {
		history := q.history[:0]
		for _, idx := range q.history {
			switch {
			case idx == at:
				continue
			case idx > at:
				history = append(history, idx-1)
			default:
				history = append(history, idx)
			}
		}
		q.history = history
	}
	if q.hasForceNext {
		switch {
		case q.forceNext == at:
			q.hasForceNext = false
			q.forceNext = -1
		case q.forceNext > at:
			q.forceNext--
		}
	}
}

// queueMoveOrder 把 rows 移到 to 之前，返回新顺序（newPos → oldIndex）、
// oldIndex → newPos 映射，以及顺序是否变化。to 的原点与 ListState.Reorder
// 一致：插到原第 to 行之前，to=长度表示末尾。
func queueMoveOrder(n int, rows []int, to int) ([]int, []int, bool) {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	seen := make(map[int]struct{}, len(rows))
	moving := make([]int, 0, len(rows))
	for _, r := range rows {
		if r < 0 || r >= n {
			continue
		}
		if _, dup := seen[r]; dup {
			continue
		}
		seen[r] = struct{}{}
		moving = append(moving, r)
	}
	if len(moving) == 0 {
		return order, order, false
	}
	for i := 1; i < len(moving); i++ {
		for j := i; j > 0 && moving[j] < moving[j-1]; j-- {
			moving[j], moving[j-1] = moving[j-1], moving[j]
		}
	}
	if to < 0 {
		to = 0
	}
	if to > n {
		to = n
	}
	insert := to
	for _, r := range moving {
		if r < to {
			insert--
		}
	}
	rest := make([]int, 0, n-len(moving))
	for i := 0; i < n; i++ {
		if _, ok := seen[i]; ok {
			continue
		}
		rest = append(rest, i)
	}
	if insert < 0 {
		insert = 0
	}
	if insert > len(rest) {
		insert = len(rest)
	}
	next := make([]int, 0, n)
	next = append(next, rest[:insert]...)
	next = append(next, moving...)
	next = append(next, rest[insert:]...)
	oldToNew := make([]int, n)
	for newPos, old := range next {
		oldToNew[old] = newPos
	}
	changed := false
	for i, pos := range oldToNew {
		if i != pos {
			changed = true
			break
		}
	}
	return next, oldToNew, changed
}

// OnChange 注册队列变更回调（S3 可据此刷新界面）；nil 取消。
func (q *Queue) OnChange(fn func()) {
	q.mu.Lock()
	q.onChange = fn
	q.mu.Unlock()
}

func (q *Queue) notify() {
	q.mu.RLock()
	fn := q.onChange
	q.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// SongFromSummary 把歌单/缓存里的 SongSummary 转成队列条目。
func SongFromSummary(s domain.SongSummary) domain.SearchSong {
	return domain.SearchSong{SongSummary: s}
}

// QualityFromPreference 把偏好字符串映射成协议音质（对齐酷狗官方档位）。
// 未知值或空值一律回落到 standard，绝不根据用户名/头像等现象猜测会员能力。
// 会员/曲目是否支持某档由取址接口决定；不支持时 ResolveQuality 会自动降级。
func QualityFromPreference(prefs store.Preferences) domain.Quality {
	switch strings.ToLower(strings.TrimSpace(prefs.Quality)) {
	case "higher":
		return domain.QualityHigher
	case "flac":
		return domain.QualityFlac
	case "high", "hires", "hi-res":
		return domain.QualityHiRes
	case "viper_tape":
		return domain.QualityViperTape
	case "viper_clear":
		return domain.QualityViperClear
	case "viper_atmos":
		return domain.QualityViperAtmos
	case "automatic":
		return domain.QualityAutomatic
	default:
		return domain.QualityStandard
	}
}

// qualityFallbackChain 返回从 want 依次向下的音质降级链，最后一定是
// standard。酷狗各档的数值越大越高，某首曲目没有某档时按此顺序降级。
func qualityFallbackChain(want domain.Quality) []domain.Quality {
	if want < domain.QualityStandard || want > domain.QualityViperAtmos {
		want = domain.QualityStandard
	}
	chain := make([]domain.Quality, 0, int(want)+1)
	for q := want; q >= domain.QualityStandard; q-- {
		chain = append(chain, q)
	}
	return chain
}

// qualityDegradable 判断取址失败是否值得降一档重试：认证、取消、输入类
// 错误换档也解决不了，直接返回；其余（无该音质/无版权 URL 等）继续降级。
func qualityDegradable(err error) bool {
	var ae *apierr.ApiError
	if errors.As(err, &ae) {
		switch ae.Kind {
		case apierr.KindAuthentication, apierr.KindCancelled, apierr.KindInput:
			return false
		}
	}
	return true
}

// Player 是播放编排对播放内核的最小依赖；*player.Player 满足它。
// 故意不包含 SetNext/Preload：S1 正在并行新增，接线留给主代理。
type Player interface {
	Open(ctx context.Context, src player.Source) error
	Play()
	Pause()
	Stop()
	Playing() bool
	SetVolume(v float64)
	Position() time.Duration
	Duration() time.Duration
	Seek(t time.Duration)
}

// PlaybackService 是播放编排入口。零值不可用，必须用 NewPlayback。
type PlaybackService struct {
	st     *store.Store
	lib    *store.Library
	client EndpointCaller
	player Player
	queue  *Queue
	now    func() time.Time
	// 启动恢复：上次播放的当前曲目与进度；首次 Play 到这首时 Seek 过去后清空。
	resumeSongID string
	resumePos    time.Duration
	// resumeAutoPlay 记录上次退出时是否正在播放：true 时主程序在窗口就绪后
	// 自动续播当前曲，false 时恢复为暂停态等待用户起播。
	resumeAutoPlay bool
}

// NewPlayback 构造播放服务；client 用于取址，player 可为 nil（只做取址时）。
func NewPlayback(st *store.Store, lib *store.Library, client EndpointCaller, p Player) *PlaybackService {
	return &PlaybackService{
		st:     st,
		lib:    lib,
		client: client,
		player: p,
		queue:  NewQueue(),
		now:    time.Now,
	}
}

// SetClock 注入时间源（播放历史用）；nil 恢复系统时钟。
func (s *PlaybackService) SetClock(now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	s.now = now
}

// Queue 返回播放队列。
func (s *PlaybackService) Queue() *Queue {
	if s.queue == nil {
		s.queue = NewQueue()
	}
	return s.queue
}

// Resolve 按偏好音质取址，并把 api 的 PlaybackSource 映射成 player.Source。
// 偏好文件损坏时回落到 standard：设置错误不应阻断播放。
func (s *PlaybackService) Resolve(ctx context.Context, song domain.SearchSong) (player.Source, error) {
	quality := domain.QualityStandard
	if s != nil && s.st != nil {
		if prefs, err := store.LoadPreferences(s.st); err == nil {
			quality = QualityFromPreference(prefs)
		}
	}
	return s.ResolveQuality(ctx, song, quality)
}

// Restore 从上次播放状态恢复队列、下标、模式与进度。队列恢复到「暂停态」：
// 播放器此时尚未装载音源，用户按播放键/空格时由 UI 触发一次完整取址 + Open
// 才会真正出声（见 Shell.togglePlay）。若上次退出时正在播放（state.Playing），
// 主程序在窗口就绪后自动续播当前曲；否则保持暂停等待用户起播。偏好关闭
// 「启动恢复上次播放」时直接返回，不动队列。
func (s *PlaybackService) Restore() {
	if s == nil || s.st == nil {
		return
	}
	if prefs, err := store.LoadPreferences(s.st); err == nil && !prefs.PlaybackResume {
		return
	}
	state, found, err := store.LoadPlaybackState(s.st)
	if err != nil {
		log.Printf("services: 读取上次播放状态失败: %v", err)
		return
	}
	if !found || len(state.Items) == 0 {
		return
	}
	items := make([]domain.SearchSong, len(state.Items))
	for i, sum := range state.Items {
		items[i] = SongFromSummary(sum)
	}
	q := s.Queue()
	q.Replace(items)
	q.SetMode(state.PlayMode)
	s.resumeAutoPlay = state.Playing
	if state.Index >= 0 && state.Index < len(items) {
		q.SetIndex(state.Index)
		if state.PositionMs > 0 {
			s.resumeSongID = items[state.Index].ID
			s.resumePos = time.Duration(state.PositionMs) * time.Millisecond
		}
	}
}

// RestoreAutoPlay 报告上次退出时是否正在播放，供主程序决定恢复后是否自动续播。
func (s *PlaybackService) RestoreAutoPlay() bool {
	if s == nil {
		return false
	}
	return s.resumeAutoPlay
}

// SaveState 把队列、下标、模式与当前进度写盘。辅助数据，失败只记日志。
func (s *PlaybackService) SaveState() {
	if s == nil || s.st == nil {
		return
	}
	q := s.Queue()
	sums := q.Summaries()
	state := store.PlaybackState{
		Items:    sums,
		Index:    q.Index(),
		PlayMode: q.Mode(),
	}
	if s.player != nil {
		posMs := s.player.Position().Milliseconds()
		// 播放器尚未装载音源（启动恢复后用户还没起播）时 Position() 恒为 0：
		// 别用 0 覆盖恢复出来的进度，否则定时保存 5 秒后就把「上次听到哪」
		// 抹掉了。保留内存里的 resumePos，等首次起播 Seek 用。
		if posMs == 0 && s.resumePos > 0 && s.resumeSongID != "" {
			if cur, ok := s.Queue().Current(); ok && cur.ID == s.resumeSongID {
				posMs = s.resumePos.Milliseconds()
			}
		}
		state.PositionMs = posMs
		// 只有真正开着音源时 Playing 才有意义；未打开时按暂停存取，
		// 避免「恢复出来的暂停队列」被误标成正在播放而自动续播。
		state.Playing = s.player.Playing()
	}
	if err := store.SavePlaybackState(s.st, state); err != nil {
		log.Printf("services: 保存上次播放状态失败: %v", err)
	}
}

// ResolveQuality 用显式音质取址；若该曲目没有所选音质，自动按档位逐级降级，
// 直到 standard。认证/取消/输入类错误不降级，直接返回。
func (s *PlaybackService) ResolveQuality(ctx context.Context, song domain.SearchSong, quality domain.Quality) (player.Source, error) {
	if s == nil || s.client == nil {
		return player.Source{}, fmt.Errorf("services: 缺少传输客户端")
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return player.Source{}, err
	}
	var lastErr error
	for _, q := range qualityFallbackChain(quality) {
		if err := ctx.Err(); err != nil {
			return player.Source{}, apierr.New(apierr.KindCancelled, "操作已取消")
		}
		src, err := resolveSource(ctx, s.client, id, song, q)
		if err == nil {
			if q != quality {
				log.Printf("services: 所选音质 %v 不可用，已自动降级到 %v", quality, q)
			}
			return src, nil
		}
		lastErr = err
		if !qualityDegradable(err) {
			return player.Source{}, err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("音源为空")
	}
	return player.Source{}, lastErr
}

// Play 取址 → 打开 → 播放 → 记录历史。
//
// TODO(S2/S3): 自动续播（OnEnd → PlayCurrent 或 queue.Next）不在本方法里接线，
// 由主代理在 player 与 S1 接口稳定后统一处理。
func (s *PlaybackService) Play(ctx context.Context, song domain.SearchSong) error {
	if s == nil || s.player == nil {
		return fmt.Errorf("services: 缺少播放器")
	}
	src, err := s.Resolve(ctx, song)
	if err != nil {
		return err
	}
	if err := s.player.Open(ctx, src); err != nil {
		return err
	}
	// 启动恢复：首次播放恢复到的当前曲目时，跳到上次的进度。
	if s.resumeSongID != "" && song.ID == s.resumeSongID && s.resumePos > 0 {
		s.player.Seek(s.resumePos)
	}
	s.resumeSongID, s.resumePos = "", 0
	s.player.Play()
	// 播放历史是辅助数据：写不进去不该让已开始的播放显示为失败。
	if err := s.RecordPlay(song.ID); err != nil {
		log.Printf("services: 播放已开始，但写入播放历史失败: %v", err)
	}
	return nil
}

// PlayCurrent 播放队列当前曲目（空队列返回错误）。
func (s *PlaybackService) PlayCurrent(ctx context.Context) error {
	if s == nil {
		return fmt.Errorf("services: 缺少播放器")
	}
	song, ok := s.Queue().Current()
	if !ok {
		return fmt.Errorf("services: 播放队列为空")
	}
	return s.Play(ctx, song)
}

// RecordPlay 追加一条播放历史（SQLite，source=playback）。
func (s *PlaybackService) RecordPlay(songID string) error {
	if s == nil || s.lib == nil {
		return fmt.Errorf("services: 缺少资料库")
	}
	if songID == "" {
		return fmt.Errorf("services: 歌曲 ID 无效")
	}
	return s.lib.RecordPlay(songID, s.now(), "playback")
}

// resolveSource 把歌曲映射成 playback.Query 再映射回 player.Source。
// 与 bridge.ResolveFunc 共用，避免两套取址语义。
func resolveSource(ctx context.Context, client EndpointCaller, id apiutil.Identity, s domain.SearchSong, quality domain.Quality) (player.Source, error) {
	songID, err := parseID("歌曲", s.ID)
	if err != nil {
		return player.Source{}, err
	}
	albumID, err := parseID("专辑", s.AlbumID)
	if err != nil {
		return player.Source{}, err
	}
	src, err := playback.Resolve(ctx, client, id, domain.Query{
		Hash: s.Hash, SongID: songID, AlbumID: albumID,
		Quality: quality, Effect: domain.EffectNone,
	})
	if err != nil {
		return player.Source{}, err
	}
	if src == nil {
		return player.Source{}, fmt.Errorf("音源为空")
	}
	// player.Open 支持主 URL 为空、仅走 Backup 的情况（player.go:52-93），
	// 故只有两者都空才判无可用 URL。
	if len(src.URLs) == 0 && len(src.BackupURLs) == 0 {
		return player.Source{}, fmt.Errorf("音源没有可用 URL")
	}
	out := player.Source{
		Backup:  append([]string(nil), src.BackupURLs...),
		Headers: nil, // tracker URL 已带 key/auth；如需额外 header 在此扩展
	}
	if len(src.URLs) > 0 {
		out.URL = src.URLs[0]
	}
	return out, nil
}
