package player

// 播放队列：播放模式、当前索引、随机已播集合与播放历史。
//
// 这份实现由 services.Queue 与 ui 的本地缺省队列共用（ui → player，
// services → player），避免两套几乎逐字相同的队列各自演化。服务层在上面
// 承接持久化与播放推进（services/playback.go 的 PlaybackService）。

import (
	"math/rand/v2"
	"strings"
	"sync"

	"probe/domain"
)

// 播放模式取值。故意用无类型字符串常量而不是命名类型：ui 不 import services
// （依赖方向），各方靠同一组字符串值对齐。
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
// 已播集合与历史（换模式即重新开始一轮）。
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
		// 索引不动，返回当前曲；调用方据此重播同一首。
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
//
// PeekNext 预测下一次 Next 会返回的曲目，但不改队列状态。随机模式无法
// 在不推进随机状态的前提下预测，返回 false（调用方回退到曲末正常续播）。
func (q *Queue) PeekNext() (domain.SearchSong, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	n := len(q.items)
	if n == 0 || q.index < 0 || q.index >= n {
		return domain.SearchSong{}, false
	}
	if q.hasForceNext {
		if q.forceNext >= 0 && q.forceNext < n {
			return q.items[q.forceNext], true
		}
		return domain.SearchSong{}, false
	}
	if q.detached {
		return q.items[q.index], true
	}
	mode := q.mode
	if mode == "" {
		mode = PlayModeSequence
	}
	switch mode {
	case PlayModeLoop:
		return q.items[(q.index+1)%n], true
	case PlayModeSingle:
		return q.items[q.index], true
	case PlayModeShuffle:
		return domain.SearchSong{}, false
	default:
		if q.index+1 >= n {
			return domain.SearchSong{}, false
		}
		return q.items[q.index+1], true
	}
}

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
// 末尾）。当前索引、一次性下一首、随机已播集合与历史都跟随原曲目移动。
// 返回顺序是否真的变化。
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

// OnChange 注册队列变更回调；nil 取消。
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
