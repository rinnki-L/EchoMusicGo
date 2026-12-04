package ui

// 播放队列：界面只依赖这个窄接口，*services.Queue 天然满足它，
// Tester 也可以注入本地实现（deps.Queue 为 nil 时用 newLocalQueue）。
//
// 依赖方向保持 ui → api/player；ui 不 import services，队列只以接口出现。
// 播放模式的取值也用字符串常量，与 services.PlayMode* 同值（理由同上）。

import (
	"math/rand/v2"
	"sync"

	"probe/domain"
)

// 播放模式取值，与 services.PlayMode* 逐字一致。
const (
	PlayModeSequence = "sequence"
	PlayModeLoop     = "loop"
	PlayModeSingle   = "single"
	PlayModeShuffle  = "shuffle"
)

// playModeOrder 是模式按钮/快捷键的循环顺序：顺序 → 列表循环 → 单曲循环 → 随机。
var playModeOrder = []string{PlayModeSequence, PlayModeLoop, PlayModeSingle, PlayModeShuffle}

// playModeLabels 与 playModeOrder 一一对应，只用文字不引入图标资源。
var playModeLabels = map[string]string{
	PlayModeSequence: "顺序",
	PlayModeLoop:     "列表循环",
	PlayModeSingle:   "单曲循环",
	PlayModeShuffle:  "随机",
}

// NormalizePlayMode 收敛到四种取值；空串与未知值回落顺序播放。
func NormalizePlayMode(mode string) string {
	for _, m := range playModeOrder {
		if m == mode {
			return m
		}
	}
	return PlayModeSequence
}

// NextPlayMode 返回循环切换的下一个模式。
func NextPlayMode(mode string) string {
	mode = NormalizePlayMode(mode)
	for i, m := range playModeOrder {
		if m == mode {
			return playModeOrder[(i+1)%len(playModeOrder)]
		}
	}
	return playModeOrder[1]
}

// playModeLabel 返回模式的中文短标签。
func playModeLabel(mode string) string {
	if label, ok := playModeLabels[NormalizePlayMode(mode)]; ok {
		return label
	}
	return playModeLabels[PlayModeSequence]
}

// Queue 是界面需要的播放队列能力，语义与 services.Queue 一致：
// 空队列索引为 -1；Next/Prev 按播放模式决定边界行为；变更后触发 OnChange。
type Queue interface {
	Len() int
	Index() int
	Current() (domain.SearchSong, bool)
	Next() (domain.SearchSong, bool)
	Prev() (domain.SearchSong, bool)
	SetIndex(i int) bool
	Items() []domain.SearchSong
	Replace(items []domain.SearchSong)
	Append(items ...domain.SearchSong)
	// InsertAfterNext 把歌曲插到下一首位置，并作为一次性强制下一首。
	InsertAfterNext(items ...domain.SearchSong) bool
	// RemoveAt 移出第 i 首；移出当前曲不中断音频，索引落到下一首。
	RemoveAt(i int) bool
	// Move 把 rows 移到 to 之前（ListState.Reorder 语义）。
	Move(rows []int, to int) bool
	// Clear 清空队列；音频不中断，之后自动续播停止。
	Clear()
	// Detached 报告当前音频是否已不在队列里（移出当前曲后继续播到结束）。
	Detached() bool
	OnChange(fn func())
	// Mode/SetMode 读写播放模式；取值见 PlayMode*。
	Mode() string
	SetMode(mode string)
}

// localQueue 是 deps.Queue 缺省时的最小实现；不持久化、不取址。
type localQueue struct {
	mu       sync.RWMutex
	items    []domain.SearchSong
	index    int
	mode     string
	randN    func(int) int
	played   map[int]bool
	history  []int
	onChange func()
	// detached/hasForceNext/forceNext 语义与 services.Queue 完全一致：
	// detached 表示当前音频已不在队列里；forceNext 是一次性「下一首播放」。
	detached     bool
	hasForceNext bool
	forceNext    int
}

func newLocalQueue(items ...domain.SearchSong) *localQueue {
	q := &localQueue{index: -1, mode: PlayModeSequence, randN: rand.IntN}
	q.Replace(items)
	return q
}

func (q *localQueue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return len(q.items)
}

func (q *localQueue) Index() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.index
}

func (q *localQueue) Current() (domain.SearchSong, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.index < 0 || q.index >= len(q.items) {
		return domain.SearchSong{}, false
	}
	return q.items[q.index], true
}

func (q *localQueue) Mode() string {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.mode == "" {
		return PlayModeSequence
	}
	return q.mode
}

func (q *localQueue) SetMode(mode string) {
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

// setRand 注入固定随机源，仅供测试复现随机顺序。
func (q *localQueue) setRand(r *rand.Rand) {
	q.mu.Lock()
	if r == nil {
		q.randN = rand.IntN
	} else {
		q.randN = r.IntN
	}
	q.mu.Unlock()
}

func (q *localQueue) Next() (domain.SearchSong, bool) {
	q.mu.Lock()
	n := len(q.items)
	if n == 0 || q.index < 0 || q.index >= n {
		q.detached = false
		q.mu.Unlock()
		return domain.SearchSong{}, false
	}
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

func (q *localQueue) Prev() (domain.SearchSong, bool) {
	q.mu.Lock()
	n := len(q.items)
	if n == 0 || q.index < 0 || q.index >= n {
		q.detached = false
		q.mu.Unlock()
		return domain.SearchSong{}, false
	}
	q.hasForceNext = false
	q.forceNext = -1
	if q.detached {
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

func (q *localQueue) SetIndex(i int) bool {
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

// Detached 报告当前音频是否已不在队列里。
func (q *localQueue) Detached() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.detached
}

func (q *localQueue) remember() {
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

// shuffleHistoryMax 与 services.Queue 保持一致。
const shuffleHistoryMax = 256

func (q *localQueue) pushHistory(idx int) {
	q.history = append(q.history, idx)
	if len(q.history) > shuffleHistoryMax {
		q.history = append(q.history[:0], q.history[len(q.history)-shuffleHistoryMax:]...)
	}
}

func (q *localQueue) pickShuffleLocked() (int, bool) {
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
		// 本轮播完：重置。把当前曲记为新一轮的「已播」起点。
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

func (q *localQueue) stepShuffleBackLocked() bool {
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

func (q *localQueue) Items() []domain.SearchSong {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := make([]domain.SearchSong, len(q.items))
	copy(out, q.items)
	return out
}

func (q *localQueue) Replace(items []domain.SearchSong) {
	q.mu.Lock()
	q.items = append([]domain.SearchSong(nil), items...)
	if len(q.items) == 0 {
		q.index = -1
	} else {
		q.index = 0
	}
	// 与 services.Queue 一致：替换后不把第 0 首记为已播。
	q.played = nil
	q.history = nil
	q.detached = false
	q.hasForceNext = false
	q.forceNext = -1
	q.mu.Unlock()
	q.notify()
}

// insertLocked 在 at 处插入 items，并同步平移当前索引、已播集合、历史与
// 一次性下一首（调用方持锁）。语义与 services.Queue 一致。
func (q *localQueue) insertLocked(at int, items []domain.SearchSong) {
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

// shiftForRemoveLocked 修正删掉 at 后的已播集合、历史与一次性下一首。
func (q *localQueue) shiftForRemoveLocked(at int) {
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

// queueMoveOrder 与 services.Queue 的同名实现一致。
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

func (q *localQueue) Append(items ...domain.SearchSong) {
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

// InsertAfterNext 语义与 services.Queue 一致。
func (q *localQueue) InsertAfterNext(items ...domain.SearchSong) bool {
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

// RemoveAt 语义与 services.Queue 一致。
func (q *localQueue) RemoveAt(i int) bool {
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
		if i < n {
			q.index = i
		} else {
			q.index = -1
		}
	case !wasDetached && i == oldIndex:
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

// Move 语义与 services.Queue 一致。
func (q *localQueue) Move(rows []int, to int) bool {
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

// Clear 语义与 services.Queue 一致。
func (q *localQueue) Clear() {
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

func (q *localQueue) OnChange(fn func()) {
	q.mu.Lock()
	q.onChange = fn
	q.mu.Unlock()
}

func (q *localQueue) notify() {
	q.mu.RLock()
	fn := q.onChange
	q.mu.RUnlock()
	if fn != nil {
		fn()
	}
}
