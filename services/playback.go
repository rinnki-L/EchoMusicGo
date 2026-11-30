package services

// 播放编排：播放队列 + 音质决策 + 取址映射 + 播放历史。
//
// 依赖方向：services → api/playback + player + store。本文件不 import ui，
// 也不调用 player 包中 S1 并行开发的新接口（SetNext/Preload）；自动续播的
// 接线留给主代理（见 Play 的 TODO）。

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"probe/api/playback"
	"probe/apiutil"
	"probe/domain"
	"probe/player"
	"probe/store"
)

// Queue 播放队列条目用 domain.SearchSong：搜索与歌单曲目都能落到这个形态
// （domain.SongSummary 用 SongFromSummary 转换）。索引 -1 表示空队列。
type Queue struct {
	mu       sync.RWMutex
	items    []domain.SearchSong
	index    int
	onChange func()
}

// NewQueue 创建队列；传空时当前索引为 -1。
func NewQueue(items ...domain.SearchSong) *Queue {
	q := &Queue{index: -1}
	q.Replace(items)
	return q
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

// Next 前进一首；末曲不环绕，返回 false 表示已到队尾。
func (q *Queue) Next() (domain.SearchSong, bool) {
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

// Prev 后退一首；首曲不环绕，返回 false 表示已到队首。
func (q *Queue) Prev() (domain.SearchSong, bool) {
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

// SetIndex 跳到指定位置；越界返回 false。
func (q *Queue) SetIndex(i int) bool {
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

// Items 返回队列副本（空队列返回空 slice 而非 nil），调用方改动不影响内部状态。
func (q *Queue) Items() []domain.SearchSong {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := make([]domain.SearchSong, len(q.items))
	copy(out, q.items)
	return out
}

// Append 追加曲目；空队列追加后当前索引指向第一首。
func (q *Queue) Append(items ...domain.SearchSong) {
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

// Replace 整体替换队列并把当前索引重置到第一首（空队列为 -1）。
func (q *Queue) Replace(items []domain.SearchSong) {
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

// QualityFromPreference 把偏好字符串映射成协议音质。
// 偏好面只有 standard/higher/flac 三档；未知值或空值一律回落到 standard，
// 绝不根据用户名/头像等现象猜测会员能力。
//
// TODO(S2): 登录态下可先调 user_vip_detail 判断会员有效期，再决定请求的
// 音质是否降级（上游 services/playback/PlaybackSourcePlan.cpp 的
// qualityAccessReason 承担同一职责）。当前不伪造会员态，也不自动降级。
func QualityFromPreference(prefs store.Preferences) domain.Quality {
	switch strings.ToLower(strings.TrimSpace(prefs.Quality)) {
	case "higher":
		return domain.QualityHigher
	case "flac":
		return domain.QualityFlac
	default:
		return domain.QualityStandard
	}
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
}

// PlaybackService 是播放编排入口。零值不可用，必须用 NewPlayback。
type PlaybackService struct {
	st     *store.Store
	lib    *store.Library
	client EndpointCaller
	player Player
	queue  *Queue
	now    func() time.Time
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

// SetQueue 替换播放队列（例如从歌单构造好后接入）。
func (s *PlaybackService) SetQueue(q *Queue) {
	if q == nil {
		q = NewQueue()
	}
	s.queue = q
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

// ResolveQuality 用显式音质取址。其余映射语义与 bridge.ResolveFunc 一致：
// 主 URL 为空时可只走 Backup；两者都空才算失败。
func (s *PlaybackService) ResolveQuality(ctx context.Context, song domain.SearchSong, quality domain.Quality) (player.Source, error) {
	if s == nil || s.client == nil {
		return player.Source{}, fmt.Errorf("services: 缺少传输客户端")
	}
	id, err := s.identity()
	if err != nil {
		return player.Source{}, err
	}
	return resolveSource(ctx, s.client, id, song, quality)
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

func (s *PlaybackService) identity() (apiutil.Identity, error) {
	if s.st == nil {
		return apiutil.Identity{}, fmt.Errorf("services: 缺少存储")
	}
	return Identity(s.st)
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
