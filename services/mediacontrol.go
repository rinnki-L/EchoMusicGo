package services

// 系统媒体控制：包装 MyGo v0.11.1 的 NowPlaying（Linux MPRIS、Windows SMTC、
// macOS MPNowPlaying），把媒体键 / 系统媒体面板的命令转成应用可执行的命令字符串，
// 并把当前曲目的元数据与播放状态（播放/暂停、进度、封面）同步过去。
//
// 对应上游 crates/echo-media-controls。MyGo 已内置各平台实现（见 nowplaying.go），
// 无需新增 D-Bus 依赖；本层只做「元数据 + 状态 + 命令映射」的薄封装，便于测试。
//
// 关于为什么不用 NowPlaying.Control(player)：player.Player 确实实现了
// mygo.MediaPlayer（Play/Pause/Stop/Playing/Seek/Position/Duration 全有），
// Control 能自动把命令转给播放器并 Sync 状态。但 Control 内部直接驱动单例
// NowPlayingModule，绕开了本层可注入的 NowPlayingBackend 接口，无法用假后端做
// 单测；且会把 play/pause/stop/seek 的处理从窗口层挪走，与现有命令路由重复。
// 因此这里显式维护状态：SetTrack 带封面，SetPlaying/SetPlayback 由播放层与
// 定时同步驱动。这正是「暂停后媒体键无法恢复」的根因修复——原先 SetTrack 从不
// 设 State，NowPlayingInfo.State 恒为默认 PlaybackPlaying，MPRIS 以为一直在播，
// 播放键永远发 MediaPause，暂停后再按也只会继续发 Pause，无法恢复。

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// 媒体命令字符串（与 mygo.MediaCommand 一一对应）。
const (
	MediaCmdPlay     = "play"
	MediaCmdPause    = "pause"
	MediaCmdStop     = "stop"
	MediaCmdNext     = "next"
	MediaCmdPrevious = "previous"
	MediaCmdSeek     = "seek"
)

// mediaCommands 是本应用对外提供的全部媒体命令。
const mediaCommands = mygo.MediaPlay | mygo.MediaPause | mygo.MediaStop |
	mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek

// NowPlayingBackend 是可注入的媒体控制后端；*mygo.NowPlayingModule 天然满足。
type NowPlayingBackend interface {
	Set(info mygo.NowPlayingInfo)
	SetPlayback(state mygo.PlaybackState, position time.Duration)
	OnCommand(fn func(cmd mygo.MediaCommand, position time.Duration)) (off func())
	Clear()
}

var _ NowPlayingBackend = mygo.NowPlaying

// MediaControlService 是系统媒体控制的编排入口。
type MediaControlService struct {
	backend NowPlayingBackend

	// mu 保护 info/trackToken，并串行化所有 backend 提交：backend.Set /
	// SetPlayback / Clear 都在持锁期间调用，避免旧调用在释放锁后被新调用超车、
	// 晚到覆盖新曲元数据或状态。
	mu      sync.Mutex
	info    mygo.NowPlayingInfo
	hasInfo bool
	// trackToken 是最近一次 SetTrack 的曲目标令牌；异步封面必须带同一个令牌
	// 才能落地，切歌（含切到无封面的新曲）后旧下载结果一律丢弃。
	trackToken uint64
}

// NewMediaControl 使用平台默认后端（mygo.NowPlaying）。
func NewMediaControl() *MediaControlService {
	return &MediaControlService{backend: mygo.NowPlaying}
}

// NewMediaControlWith 注入后端（测试用）。
func NewMediaControlWith(backend NowPlayingBackend) *MediaControlService {
	return &MediaControlService{backend: backend}
}

// Available 报告后端是否就绪（当前恒真：mygo.NowPlaying 是非 nil 单例）。
func (s *MediaControlService) Available() bool { return s != nil && s.backend != nil }

// SetTrack 更新系统媒体面板显示的曲目元数据：标题/歌手/专辑/时长/封面位图。
// 新曲默认按「从头播放」呈现；调用方随后用 SetPlaying/SetPlayback 校正真实状态。
// 返回本曲的令牌，异步封面下载完成后必须原样传给 SetArtwork 才能落地。
func (s *MediaControlService) SetTrack(title, artist, album string, duration time.Duration, artwork []byte) uint64 {
	if !s.Available() {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trackToken++
	token := s.trackToken
	s.info = mygo.NowPlayingInfo{
		Title: title, Artist: artist, Album: album,
		Duration: duration, Artwork: artwork,
		State: mygo.PlaybackPlaying, Position: 0,
		Commands: mediaCommands,
	}
	s.hasInfo = true
	s.backend.Set(s.info)
	return token
}

// SetArtwork 更新指定曲目的封面位图（封面异步下载完成后调用），保留其余元数据
// 与最新状态/进度。token 必须是 SetTrack 的返回值；曲目已切换、被 Clear 或
// token 为 0 时忽略并返回 false。
func (s *MediaControlService) SetArtwork(token uint64, artwork []byte) bool {
	if !s.Available() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasInfo || token == 0 || token != s.trackToken {
		return false
	}
	s.info.Artwork = artwork
	s.backend.Set(s.info)
	return true
}

// SetPlayback 同步播放状态与当前位置。这是修复「暂停后媒体键无法恢复」的关键：
// 把真实 State 写回，MPRIS 的播放/暂停切换才知道当前是播放还是暂停。
func (s *MediaControlService) SetPlayback(state mygo.PlaybackState, position time.Duration) {
	if !s.Available() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.info.State, s.info.Position = state, position
	s.backend.SetPlayback(state, position)
}

// SetPlaying 是 SetPlayback 的布尔便捷入口：playing 为真 -> PlaybackPlaying；
// 否则按 MyGo syncLocked 的同一规则区分暂停与停止（位置 0 或到曲末为 Stopped，
// 其余为 Paused），避免 p.Stop() 后的面板显示成暂停。
func (s *MediaControlService) SetPlaying(playing bool, position time.Duration) {
	if !s.Available() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := playbackStateFor(playing, position, s.info.Duration)
	s.info.State, s.info.Position = state, position
	s.backend.SetPlayback(state, position)
}

// playbackStateFor 对齐 mygo NowPlayingModule.syncLocked 的状态映射。
func playbackStateFor(playing bool, position, duration time.Duration) mygo.PlaybackState {
	if playing {
		return mygo.PlaybackPlaying
	}
	if position == 0 || (duration > 0 && position >= duration) {
		return mygo.PlaybackStopped
	}
	return mygo.PlaybackPaused
}

// Clear 移除系统媒体面板内容，并让所有尚未落地的封面令牌失效。
func (s *MediaControlService) Clear() {
	if !s.Available() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hasInfo = false
	s.trackToken++
	s.info = mygo.NowPlayingInfo{}
	s.backend.Clear()
}

// OnCommand 注册媒体命令回调，命令以字符串给出（play/pause/stop/next/previous/seek）。
// position 是 seek 的目标位置（其它命令为当前位置）。返回解绑函数。
func (s *MediaControlService) OnCommand(fn func(cmd string, position time.Duration)) (off func()) {
	if !s.Available() || fn == nil {
		return func() {}
	}
	return s.backend.OnCommand(func(cmd mygo.MediaCommand, position time.Duration) {
		if name := mediaCommandName(cmd); name != "" {
			fn(name, position)
		}
	})
}

func mediaCommandName(cmd mygo.MediaCommand) string {
	switch cmd {
	case mygo.MediaPlay:
		return MediaCmdPlay
	case mygo.MediaPause:
		return MediaCmdPause
	case mygo.MediaStop:
		return MediaCmdStop
	case mygo.MediaNext:
		return MediaCmdNext
	case mygo.MediaPrevious:
		return MediaCmdPrevious
	case mygo.MediaSeek:
		return MediaCmdSeek
	default:
		return ""
	}
}
