package main

// 双轨交叠淡变的接线层：Player 负责两条解码链的等功率混音，这里负责在
// 曲末前预测下一首、复用 Preload 已解析的源，并在交叠成功后推进队列/历史。
//
// 只处理可预测模式（顺序/列表循环/单曲循环）；随机模式 PeekNext 返回
// false，自然走曲末单解码淡变。没有 pending 时 Player 会按候选链现开，
// 仍可交叠，只是起播延迟略高。

import (
	"context"
	"log"
	"time"

	"probe/player"
)

func (s *appServices) setPreparedNext(songID string, src player.Source) {
	if s == nil {
		return
	}
	s.preparedMu.Lock()
	s.preparedNextID = songID
	s.preparedNextSource = src
	s.preparedMu.Unlock()
}

func (s *appServices) takePreparedNext(songID string) (player.Source, bool) {
	if s == nil || songID == "" {
		return player.Source{}, false
	}
	s.preparedMu.Lock()
	defer s.preparedMu.Unlock()
	if s.preparedNextID != songID {
		return player.Source{}, false
	}
	src := s.preparedNextSource
	s.preparedNextID = ""
	s.preparedNextSource = player.Source{}
	return src, true
}

// crossfadeLoop 每 200ms 检查一次是否进入交叠窗口。窗口由 Player 当前
// Duration/Position 与淡变设置决定；调度开销可忽略。
func (s *appServices) crossfadeLoop() {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		s.maybeCrossfade()
	}
}

func (s *appServices) maybeCrossfade() {
	if s == nil || s.p == nil || s.queue == nil || s.playback == nil {
		return
	}
	settings := s.p.Crossfade()
	if !settings.Enabled || settings.Duration <= 0 {
		return
	}
	if !s.p.Playing() {
		return
	}
	dur := s.p.Duration()
	pos := s.p.Position()
	if dur <= 0 || pos <= 0 {
		return
	}
	remaining := dur - pos
	if remaining <= 0 || remaining > settings.Duration {
		return
	}
	// 睡眠定时「播完当前曲」：不交叠，让曲末逻辑确定性地暂停/退出。
	if s.sleepTimer != nil && s.sleepTimer.ShouldHaltAtTrackEnd() {
		return
	}
	next, ok := s.queue.PeekNext()
	if !ok || next.ID == "" || next.ID == s.currentSongIDForCrossfade() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	src, ok := s.takePreparedNext(next.ID)
	if !ok {
		var err error
		src, err = s.playback.Resolve(ctx, next)
		if err != nil {
			return
		}
	}
	if err := s.p.StartCrossfade(ctx, src); err != nil {
		// 当前曲可能已结束/淡变被关闭：交给曲末正常续播。
		return
	}
	// 交叠已真正开始，才推进队列并写历史（失败时队列保持原状，曲末回退）。
	got, ok := s.queue.Next()
	if !ok {
		return
	}
	if got.ID != next.ID {
		// 极少数一次性「下一首播放」在窗口内被改动：以队列实际前进为准。
		next = got
	}
	s.switchListenedSong("", pos.Milliseconds())
	s.cachePlayedSong(next)
	if err := s.playback.RecordPlay(next.ID); err != nil {
		log.Printf("写入播放历史失败: %v", err)
	}
	s.setListenedSong(next.ID)
	s.updateNowPlaying(next)
}

// currentSongIDForCrossfade 只用于避免单曲循环时同曲交叠；返回空串表示
// 没有当前曲。
func (s *appServices) currentSongIDForCrossfade() string {
	if s == nil || s.queue == nil {
		return ""
	}
	if song, ok := s.queue.Current(); ok {
		return song.ID
	}
	return ""
}
