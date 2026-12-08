package ui

// 播放队列：界面只依赖这个窄接口，*services.Queue 与 *player.Queue 天然满足它。
//
// 队列实现已收敛到 player（ui → player；services → player），这里只保留
// 界面需要的接口、模式标签与 deps.Queue 缺省时的薄适配，不再各写一份队列。

import (
	"probe/domain"
	"probe/player"
)

// 播放模式取值，与 player.PlayMode* 同值（界面不 import services）。
const (
	PlayModeSequence = player.PlayModeSequence
	PlayModeLoop     = player.PlayModeLoop
	PlayModeSingle   = player.PlayModeSingle
	PlayModeShuffle  = player.PlayModeShuffle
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
//
// 这里故意只接受精确值（不 trim/不 lower），沿用界面侧旧行为；服务层
// player.NormalizePlayMode 更宽松。两者都只影响模式字符串的容错，不改
// 队列推进语义。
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

// Queue 是界面需要的播放队列能力，语义与 player.Queue（services.Queue）一致：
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

// localQueue 是 deps.Queue 缺省时的最薄队列：复用 player.Queue 实现，
// 只在 SetMode 处沿用界面较严格的模式归一，不持久化、不取址。
type localQueue struct {
	*player.Queue
}

func newLocalQueue(items ...domain.SearchSong) *localQueue {
	return &localQueue{Queue: player.NewQueue(items...)}
}

// SetMode 用界面侧归一规则收敛后交给共享实现；其余方法由内嵌 *player.Queue 提供。
func (q *localQueue) SetMode(mode string) {
	q.Queue.SetMode(NormalizePlayMode(mode))
}
