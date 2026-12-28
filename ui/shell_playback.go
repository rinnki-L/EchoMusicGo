package ui

import (
	"context"
	"fmt"
	"log"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func (s *Shell) syncQueueCurrent() {
	if s.queue == nil {
		return
	}
	// 云盘播放不经过队列：若此刻正在放云盘曲目，别用队列里的旧曲覆盖它。
	if s.cloudPlaying {
		return
	}
	// 移出当前曲后音频继续播到结束；此时队列索引已指向下一首，别提前把
	// 播放栏改成下一首。自动续播消费 detached 后本函数才会对齐下一首。
	if s.queue.Detached() {
		return
	}
	song, ok := s.queue.Current()
	if !ok || song.ID == "" || song.ID == s.nowPlaying.ID {
		return
	}
	// 自动续播/外部切歌也是一个新的播放代际：作废在途的播放结果与伴奏切换。
	s.playGen++
	s.nowPlaying = song
	s.hasPlaying = true
	s.playErr = ""
	s.resetAccompaniment()
	s.ensureLyrics()
	// 自动续播/交叠后队列当前曲已变：继续预取下一首，保持双轨淡变链路。
	s.preloadNext()
}

// syncPlayMode 让界面副本跟随队列上的模式（main.go/托盘等外部改动后）。
func (s *Shell) syncPlayMode() {
	if s.queue == nil {
		return
	}
	s.playMode = NormalizePlayMode(s.queue.Mode())
}

// currentPlayMode 返回队列上的模式，队列未接入时按顺序播放。
func (s *Shell) currentPlayMode() string {
	if s.queue == nil {
		return PlayModeSequence
	}
	return NormalizePlayMode(s.queue.Mode())
}

// playRows 把一组歌曲设为队列并从第 i 首开始播放。
func (s *Shell) playRows(rows []SearchRow, i int) {
	if i < 0 || i >= len(rows) || s.queue == nil {
		return
	}
	s.queue.Replace(songsOf(rows))
	s.queue.SetIndex(i)
	s.playSong(rows[i].Song)
}

// playSong 立即更新「正在播放」状态，再异步取址/打开/播放。
func (s *Shell) playSong(song domain.SearchSong) {
	s.cloudPlaying = false // 回到普通播放：队列同步恢复接管 nowPlaying
	gen := s.beginPlay(song)
	s.ensureLyrics()
	s.refresh()
	if s.deps.Play == nil {
		s.applyPlay(gen, fmt.Errorf("未接入播放服务"))
		return
	}
	play := s.deps.Play
	go func() {
		err := play(context.Background(), song)
		s.update(func() { s.applyPlay(gen, err) })
		if err == nil {
			s.preloadNext()
		}
	}()
}

// beginPlay 只改状态，返回本次播放的代号；测试直接调用它，不起 goroutine。
func (s *Shell) beginPlay(song domain.SearchSong) uint64 {
	s.playGen++
	s.nowPlaying = song
	s.hasPlaying = true
	s.playErr = ""
	s.resetAccompaniment()
	// 切歌：A-B 循环点不跨曲保留（播放器在 adoptInner 里也会清掉实际区间）。
	s.loopHasA, s.loopHasB = false, false
	s.loopA, s.loopB = 0, 0
	return s.playGen
}

func (s *Shell) applyPlay(gen uint64, err error) {
	if gen != s.playGen {
		return
	}
	if err != nil {
		log.Printf("ui: 播放失败: %v", err)
		s.playErr = "播放失败：" + s.briefReason(err) + "。可换一首或检查网络"
		s.refresh()
	}
}

// preloadNext 在后台预取队列的下一首；失败只记日志。
// 随机模式的下一首要消费随机状态才能确定，预取会打乱「已播集合」，
// 因此跳过（少一次预取，不影响正确性）。
func (s *Shell) preloadNext() {
	preload := s.deps.Preload
	if preload == nil || s.queue == nil {
		return
	}
	next, ok := s.peekNext()
	if !ok {
		return
	}
	go func() {
		if err := preload(context.Background(), next); err != nil {
			log.Printf("ui: 预取下一首失败: %v", err)
		}
	}()
}

// peekNext 按播放模式预测下一首，不改队列状态。
func (s *Shell) peekNext() (domain.SearchSong, bool) {
	items := s.queue.Items()
	idx := s.queue.Index()
	if idx < 0 || idx >= len(items) {
		return domain.SearchSong{}, false
	}
	switch NormalizePlayMode(s.queue.Mode()) {
	case PlayModeSequence:
		if idx+1 >= len(items) {
			return domain.SearchSong{}, false
		}
		return items[idx+1], true
	case PlayModeLoop:
		return items[(idx+1)%len(items)], true
	case PlayModeSingle:
		return items[idx], true
	default: // shuffle：见 preloadNext 的说明
		return domain.SearchSong{}, false
	}
}

// selectNext 前进一首，边界行为由队列的播放模式决定。
func (s *Shell) selectNext() (domain.SearchSong, bool) {
	if s.queue == nil {
		return domain.SearchSong{}, false
	}
	return s.queue.Next()
}

// selectPrev 后退一首，边界行为由队列的播放模式决定。
func (s *Shell) selectPrev() (domain.SearchSong, bool) {
	if s.queue == nil {
		return domain.SearchSong{}, false
	}
	return s.queue.Prev()
}

// playerHasSource 报告播放器是否真的已装载音源；实现方没有该能力时按已装载
// 处理，保持与原行为一致。
func (s *Shell) playerHasSource() bool {
	if h, ok := s.player.(interface{ HasSource() bool }); ok {
		return h.HasSource()
	}
	return true
}

// togglePlay 播放/暂停切换；空队列时先尝试播当前项。
func (s *Shell) togglePlay() {
	if s.player == nil {
		s.playErr = "未接入播放器"
		return
	}
	if s.player.Playing() {
		s.player.Pause()
		s.refresh()
		return
	}
	// hasPlaying 只表示「界面上有一首当前曲」——启动恢复（Restore）会把它设成
	// true，但播放器当时并没有 Open 过音源。此时直接 player.Play() 在 player.go
	// 里对 inner==nil 是静默无操作，用户按空格/播放键就「没反应」。所以只要
	// 播放器还没装载音源，就走一次完整取址 + Open + Play。
	if !s.hasPlaying || !s.playerHasSource() {
		if s.queue != nil {
			if song, ok := s.queue.Current(); ok {
				s.playSong(song)
				return
			}
		}
		s.playErr = "队列为空：先搜索或打开歌单"
		s.refresh()
		return
	}
	s.player.Play()
	s.refresh()
}

// ResumeRestored 在启动恢复后按上次播放/暂停态起播：调用方已确认上次是播放中
// 时，对尚未装载音源的恢复曲目走一次完整播放（取址 + Open + Play）。暂停态
// 不调用本方法，恢复后保持暂停、等用户按键起播。
func (s *Shell) ResumeRestored() {
	if !s.hasPlaying || s.playerHasSource() || s.queue == nil {
		return
	}
	song, ok := s.queue.Current()
	if !ok {
		return
	}
	s.playSong(song)
}

// prevSong / nextSong 是播放栏按钮的动作。
func (s *Shell) prevSong() {
	song, ok := s.selectPrev()
	if !ok {
		s.playErr = "已经是第一首"
		return
	}
	s.playSong(song)
}

func (s *Shell) nextSong() {
	song, ok := s.selectNext()
	if !ok {
		s.playErr = "已经是最后一首"
		return
	}
	s.playSong(song)
}

// jumpQueue 跳到队列第 i 首并播放（队列抽屉点击）。
func (s *Shell) jumpQueue(i int) {
	if s.queue == nil || !s.queue.SetIndex(i) {
		return
	}
	song, ok := s.queue.Current()
	if !ok {
		return
	}
	s.playSong(song)
}

// cyclePlayMode 循环切换播放模式（顺序 → 列表循环 → 单曲循环 → 随机），
// 写到队列上并持久化。保存失败只提示，模式仍然生效。
func (s *Shell) cyclePlayMode() {
	if s.queue == nil {
		return
	}
	next := NextPlayMode(s.queue.Mode())
	s.queue.SetMode(next)
	s.playMode = next
	save := s.deps.SavePlayMode
	if save == nil {
		s.notice = "未接入设置服务：播放模式只在本次运行生效"
		s.refresh()
		return
	}
	if err := save(next); err != nil {
		log.Printf("ui: 保存播放模式失败: %v", err)
		s.notice = "保存播放模式失败：" + s.briefReason(err) + "。本次运行仍按「" +
			playModeLabel(next) + "」播放"
		s.refresh()
		return
	}
	s.notice = "已切换播放模式：「" + playModeLabel(next) + "」"
	s.refresh()
}

// coverElem 按 URL 显示封面；shape 取封面语义圆角（CoverMedia 6 /
// CoverCard 10 / CoverCircle w/2），不再由调用点各传数字。
// 缓存未命中时起一次异步下载，失败/无 URL 显示占位。
// 占位对齐上游 EchoCover.qml:31-33,57：hover 面色 + 半边长音符 + 0.3 不透明度。
func (s *Shell) coverElem(c *ui.Context, url string, w, h float32, shape CoverShape) ui.Element {
	t := c.Theme()
	radius := shape.radius(min32(w, h))
	if bm := s.covers.get(url); bm != nil {
		return ui.Image(c, bm).Width(w).Height(h).Fit(ui.Cover).Radius(radius)
	}
	if url != "" {
		s.covers.request(url)
	}
	return ui.Box(c).Width(w).Height(h).Background(t.SurfaceHover).Radius(radius).
		Center().Children(func() {
		ui.Text(c, "♪").FontSize(min32(w, h) * 0.5).TextColor(t.Text).Opacity(0.3)
	})
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
