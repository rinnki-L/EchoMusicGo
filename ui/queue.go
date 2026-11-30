package ui

// 播放队列：界面只依赖这个窄接口，*services.Queue 天然满足它，
// Tester 也可以注入本地实现（deps.Queue 为 nil 时用 newLocalQueue）。
//
// 依赖方向保持 ui → api/player；ui 不 import services，队列只以接口出现。

import (
	"sync"

	"probe/domain"
)

// Queue 是界面需要的播放队列能力，语义与 services.Queue 一致：
// 空队列索引为 -1；Next/Prev 在队尾/队首不环绕；变更后触发 OnChange。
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
}

// localQueue 是 deps.Queue 缺省时的最小实现；不持久化、不取址。
type localQueue struct {
	mu       sync.RWMutex
	items    []domain.SearchSong
	index    int
	onChange func()
}

func newLocalQueue(items ...domain.SearchSong) *localQueue {
	q := &localQueue{index: -1}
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

func (q *localQueue) Next() (domain.SearchSong, bool) {
	q.mu.Lock()
	if q.index+1 >= len(q.items) {
		q.mu.Unlock()
		return domain.SearchSong{}, false
	}
	q.index++
	item := q.items[q.index]
	q.mu.Unlock()
	q.notify()
	return item, true
}

func (q *localQueue) Prev() (domain.SearchSong, bool) {
	q.mu.Lock()
	if q.index <= 0 {
		q.mu.Unlock()
		return domain.SearchSong{}, false
	}
	q.index--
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
	q.mu.Unlock()
	q.notify()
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
