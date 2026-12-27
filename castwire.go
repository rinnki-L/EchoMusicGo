package main

// 投屏接线：把 services.CastService 接到 UI。两件事：
//
//  1. castRouter —— 包一层 *player.Player，投屏激活时把「播放/暂停/停止/定位/
//     音量/进度读取」转给投放会话，否则原样转给本机播放器。UI 里 86 处
//     s.player.* 调用不用改，投屏时自动作用到远端的设备。
//  2. castDeps —— 把 services.CastSnapshot 映射成 ui.CastState，并把设备连接、
//     断开、刷新等回调暴露给投屏面板。

import (
	"time"

	"probe/domain"
	"probe/player"
	"probe/services"
	appui "probe/ui"
)

// castRouter 在投屏激活时把播放控制改道到投放会话。
type castRouter struct {
	*player.Player
	cast *services.CastService
}

func newCastRouter(p *player.Player, c *services.CastService) *castRouter {
	return &castRouter{Player: p, cast: c}
}

// active 只把「远端播放」的 DLNA 会话当作播放控制目标；AirPlay 是本机解码的
// 输出路由，播放/暂停/进度仍由本机 player 处理。
func (r *castRouter) active() bool {
	return r.cast != nil && r.cast.RemotePlayback()
}

// Play / Pause / Stop / Seek / SetVolume 投屏时下发给设备，否则走本机。
func (r *castRouter) Play() {
	if r.active() {
		r.cast.Play()
		return
	}
	r.Player.Play()
}

func (r *castRouter) Pause() {
	if r.active() {
		r.cast.Pause()
		return
	}
	r.Player.Pause()
}

func (r *castRouter) Stop() {
	if r.active() {
		r.cast.Stop()
		return
	}
	r.Player.Stop()
}

func (r *castRouter) Seek(t time.Duration) {
	if r.active() {
		r.cast.Seek(t)
		return
	}
	r.Player.Seek(t)
}

func (r *castRouter) SetVolume(v float64) {
	if r.cast != nil && r.cast.Active() {
		// 投屏设备音量上限 100%（对齐上游 PlaybackVolumePanel：投屏时 maximumVolume=100），
		// 本机 >100% 的软件增益不适用于远端设备。
		remote := v
		if remote > 1 {
			remote = 1
		}
		if remote < 0 {
			remote = 0
		}
		r.cast.SetVolume(remote)
	}
	// 始终同步本机音量：断开投屏后本机接着用时音量一致。AirPlay 期间本机
	// 输出由 SetOutputMute 静音，这里的音量只影响断开后的音量。
	r.Player.SetVolume(v)
}

func (r *castRouter) Playing() bool {
	if r.active() {
		return r.cast.Playing()
	}
	return r.Player.Playing()
}

func (r *castRouter) Position() time.Duration {
	if r.active() {
		return r.cast.Position()
	}
	return r.Player.Position()
}

func (r *castRouter) Duration() time.Duration {
	if r.active() {
		return r.cast.Duration()
	}
	return r.Player.Duration()
}

func (r *castRouter) HasSource() bool {
	if r.active() {
		return r.cast.HasMedia()
	}
	return r.Player.HasSource()
}

// castDeps builds the UI-facing cast surface; nil when the cast service is off.
func castDeps(c *services.CastService, queue *services.Queue, p *player.Player) *appui.CastDeps {
	if c == nil {
		return nil
	}
	return &appui.CastDeps{
		Refresh:       c.Refresh,
		StopDiscovery: c.StopDiscovery,
		State:         func() appui.CastState { return mapCastState(c.Snapshot()) },
		Connect: func(id string) {
			// DLNA 是远端播放，先停本机；AirPlay 需要本机继续解码供 PCM tap，
			// 由 services 层在连接成功后起播当前曲并静音本机输出。
			if p != nil && c.ProtocolOf(id) != "AirPlay" {
				p.Pause()
			}
			var song *domain.SearchSong
			if queue != nil {
				if cur, ok := queue.Current(); ok {
					s := cur
					song = &s
				}
			}
			c.Connect(id, song)
		},
		Disconnect: c.Disconnect,
	}
}

func mapCastState(s services.CastSnapshot) appui.CastState {
	out := appui.CastState{
		Searching:  s.Searching,
		Err:        s.Err,
		Active:     s.Active,
		Connecting: s.Connecting,
		DeviceName: s.DeviceName,
		Playing:    s.Playing,
		Position:   s.Position,
		Duration:   s.Duration,
		Volume:     s.Volume,
		HasMedia:   s.HasMedia,
	}
	if len(s.Devices) > 0 {
		out.Devices = make([]appui.CastDevice, len(s.Devices))
		for i, d := range s.Devices {
			out.Devices[i] = appui.CastDevice{
				ID: d.ID, Name: d.Name, Detail: d.Detail, Protocol: d.Protocol,
				Available: d.Available, Resolving: d.Resolving,
			}
		}
	}
	return out
}
