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
		q.mu.Unlock()
		return domain.SearchSong{}, false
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
		q.mu.Unlock()
		return domain.SearchSong{}, false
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
	q.remember()
	q.mu.Unlock()
	q.notify()
	return true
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
	q.mu.Unlock()
	q.notify()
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
		q.remember()
	}
	q.mu.Unlock()
	q.notify()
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
