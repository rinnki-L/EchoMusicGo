package services

// 系统媒体控制：包装 MyGo v0.10.0 的 NowPlaying（Linux MPRIS、Windows SMTC、
// macOS MPNowPlaying），把媒体键 / 系统媒体面板的命令转成应用可执行的命令字符串。
//
// 对应上游 crates/echo-media-controls。MyGo 已内置各平台实现（见 nowplaying.go），
// 无需新增 D-Bus 依赖；本层只做「元数据 + 命令映射」的薄封装，便于测试。

import (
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

// NowPlayingBackend 是可注入的媒体控制后端；*mygo.NowPlayingModule 天然满足。
type NowPlayingBackend interface {
	Set(info mygo.NowPlayingInfo)
	OnCommand(fn func(cmd mygo.MediaCommand, position time.Duration)) (off func())
	Clear()
}

var _ NowPlayingBackend = mygo.NowPlaying

// MediaControlService 是系统媒体控制的编排入口。
type MediaControlService struct {
	backend NowPlayingBackend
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

// SetTrack 更新系统媒体面板显示的曲目元数据。
func (s *MediaControlService) SetTrack(title, artist, album string, duration time.Duration) {
	if !s.Available() {
		return
	}
	s.backend.Set(mygo.NowPlayingInfo{
		Title: title, Artist: artist, Album: album, Duration: duration,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaStop |
			mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
}

// Clear 移除系统媒体面板内容。
func (s *MediaControlService) Clear() {
	if s.Available() {
		s.backend.Clear()
	}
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
