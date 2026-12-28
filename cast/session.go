package cast

// DLNA 投放会话（DlnaSession）：持有一台设备的 AVTransport/RenderingControl
// 端点与一个媒体中转，负责装载音源、下发传输控制，并轮询 GetPositionInfo /
// GetTransportInfo 同步播放状态与进度。它不是第二个播放队列——只镜像渲染器
// 的真实状态，供上层 UI 显示与自动续播。
//
// 并发约定：所有动作方法（Load/Play/Pause/Stop/Seek/SetVolume）由 CastService
// 的单一 worker goroutine 串行调用，可阻塞；Status/Status 可被 UI 线程随时读取，
// 由 mu 保护；轮询在独立 goroutine 里更新状态并通过回调上报。

import (
	"context"
	"strings"
	"sync"
	"time"
)

const (
	pollInterval = time.Second
	// endSlack：判定自然播完时，允许位置距终点 2.5s 内（DlnaSession::naturalEnd）。
	endSlack = 2500 * time.Millisecond
	// 回卷检测对齐 DlnaSession::loopRestart（DlnaSession.cpp:127-137）：
	// 至少稳定 10s、上一位置距终点 15s 内、回退至少 10s、新位置在开头
	// 15s（短曲 30%）内。部分渲染器不报 STOPPED 而是把同一曲循环重来，
	// 这时靠位置回卷识别一次自然结束，供上层续播。
	loopStable     = 10 * time.Second
	loopEndWindow  = 15 * time.Second
	loopBackMin    = 10 * time.Second
	loopStartSlack = 15 * time.Second
	// commandGrace 是传输命令后的观察宽限：上游 m_commandTime 2.5s 内
	// pending，回卷与自然结束判定都跳过，避免用户 Seek 被误判成播完。
	commandGrace = 2500 * time.Millisecond
	// offlineLimit：连续多少次轮询失败视为设备失联。
	offlineLimit = 3
	// closePollWait：Session.Close 等待轮询 goroutine 退出的上限。轮询用 4s
	// 超时的 SOAP 调用，这里留一点余量；超时也放弃，绝不永久阻塞。
	closePollWait = 5 * time.Second
)

// Session is one connected renderer session.
type Session struct {
	dev   *Device
	av    *Service
	rc    *Service
	relay *Relay

	mu            sync.Mutex
	uri           string
	token         string
	release       func()
	status        Status
	onState       func(Status)
	onEnded       func()
	onExpired     func()
	sinkProto     string
	endedFired    bool
	seenPlay      bool
	lastPos       time.Duration // 上一次 playing 且无 pending 命令的位置；-1=无效
	loopGuard     time.Time     // Load/Seek 成功后开始计稳定时间
	commandAt     time.Time     // 最近一次传输命令时间（Pending 宽限）
	sourceExpired bool          // 当前 token 的 401/403/410 只通知一次
	loading       bool          // Load 进行中：pollOnce 直接返回，不拿新 token 配旧状态
	offline       int
	closed        bool
	pollStop      chan struct{}
	pollDone      chan struct{}

	// now 允许测试注入时钟；生产为 nil（time.Now）。
	now func() time.Time
}

func (s *Session) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// NewSession binds dev to relay; returns ErrNoAVTransport when the device cannot
// play (no AVTransport control service).
func NewSession(dev *Device, relay *Relay) (*Session, error) {
	if dev == nil {
		return nil, ErrNotConnected
	}
	av := dev.AVTransport()
	if av == nil {
		return nil, ErrNoAVTransport
	}
	return &Session{dev: dev, av: av, rc: dev.RenderingControl(), relay: relay, status: Status{Volume: -1}, lastPos: -1}, nil
}

// SetOnState registers a callback fired after every status change.
func (s *Session) SetOnState(fn func(Status)) {
	s.mu.Lock()
	s.onState = fn
	s.mu.Unlock()
}

// SetOnEnded registers a callback fired once when the renderer reaches the end of
// the loaded track naturally.
func (s *Session) SetOnEnded(fn func()) {
	s.mu.Lock()
	s.onEnded = fn
	s.mu.Unlock()
}

// SetOnSourceExpired registers a callback fired when the relay's upstream for the
// current token answers 401/403/410 (signed URL expired). The upper layer should
// re-Resolve and Load a fresh source.
func (s *Session) SetOnSourceExpired(fn func()) {
	s.mu.Lock()
	s.onExpired = fn
	s.mu.Unlock()
}

// ProtocolInfo returns the renderer's advertised Sink protocolInfo (best-effort,
// empty when unknown). Not a credential; safe to surface.
func (s *Session) ProtocolInfo() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sinkProto
}

// FetchProtocolInfo does a best-effort ConnectionManager GetProtocolInfo to learn
// which MIME/format the renderer accepts. Errors are ignored (device may lack
// ConnectionManager); a failure never blocks loading or playback.
func (s *Session) FetchProtocolInfo(ctx context.Context) {
	cm := s.dev.ConnectionManager()
	if cm == nil {
		return
	}
	out, err := s.dev.Action(ctx, cm, "GetProtocolInfo", nil)
	if err != nil {
		return
	}
	if sink := out["Sink"]; sink != "" {
		s.mu.Lock()
		s.sinkProto = sink
		s.mu.Unlock()
	}
}

// Status returns the latest mirrored status.
func (s *Session) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Device exposes the underlying device for label/address use.
func (s *Session) Device() *Device { return s.dev }

// ReadVolume queries the renderer's current master volume (0..100). A device
// without RenderingControl returns -1 without error.
func (s *Session) ReadVolume(ctx context.Context) (float64, error) {
	if s.rc == nil {
		return -1, nil
	}
	out, err := s.dev.Action(ctx, s.rc, "GetVolume", []Arg{{Name: "InstanceID", Value: "0"}, {Name: "Channel", Value: "Master"}})
	if err != nil {
		return -1, err
	}
	if v, ok := out["CurrentVolume"]; ok {
		var n int
		for _, r := range v {
			if r < '0' || r > '9' {
				n = -1
				break
			}
			n = n*10 + int(r-'0')
		}
		if n >= 0 {
			if n > 100 {
				n = 100
			}
			s.mu.Lock()
			s.status.Volume = float64(n)
			s.mu.Unlock()
			return float64(n), nil
		}
	}
	return -1, nil
}

// Load registers src on the relay, points AVTransport at it and selects NORMAL
// play mode. It does not start playback (call Play after).
func (s *Session) Load(ctx context.Context, m Media, src Source) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrSessionClosed
	}
	s.loading = true
	oldRelease := s.release
	s.release = nil
	s.mu.Unlock()
	if oldRelease != nil {
		oldRelease()
	}

	mediaURL, release := s.relay.Register(src)
	tok := lastPathSegment(mediaURL)
	// 先把当前 token 与过期处理器装好，再让设备去拉流：设备可能在
	// SetAVTransportURI 返回前就发首个 Range 请求并收到 401/403/410。
	s.mu.Lock()
	s.token = tok
	s.sourceExpired = false
	s.mu.Unlock()
	if s.relay != nil {
		s.relay.SetOnExpired(func(t string) {
			s.mu.Lock()
			// 先在锁内确认真的是当前 token，再消费 one-shot；旧 token 的迟到
			// 回调不能把新 token 的 sourceExpired 置脏。
			if s.token != t || s.sourceExpired {
				s.mu.Unlock()
				return
			}
			s.sourceExpired = true
			cb := s.onExpired
			s.mu.Unlock()
			if cb != nil {
				cb()
			}
		})
	}
	fail := func() {
		release()
		s.mu.Lock()
		s.loading = false
		if s.token == tok {
			s.token = ""
			s.sourceExpired = false
			s.status.Loaded = false
		}
		s.mu.Unlock()
	}
	mime := m.MIME
	if mime == "" {
		mime = mimeForURL(src.URL)
	}
	didl := buildDIDL(Media{
		Title: m.Title, Artist: m.Artist, Album: m.Album, CoverURL: m.CoverURL, Duration: m.Duration, MIME: mime,
	}, mediaURL)

	if _, err := s.dev.Action(ctx, s.av, "SetAVTransportURI", []Arg{
		{Name: "InstanceID", Value: "0"},
		{Name: "CurrentURI", Value: mediaURL},
		{Name: "CurrentURIMetaData", Value: didl},
	}); err != nil {
		fail()
		return err
	}
	if _, err := s.dev.Action(ctx, s.av, "SetPlayMode", []Arg{
		{Name: "InstanceID", Value: "0"},
		{Name: "NewPlayMode", Value: "NORMAL"},
	}); err != nil {
		fail()
		return err
	}

	now := s.clock()
	s.mu.Lock()
	s.loading = false
	s.uri = mediaURL
	s.token = tok
	s.release = release
	s.status = Status{Loaded: true, Duration: m.Duration, Volume: s.status.Volume}
	s.endedFired = false
	s.seenPlay = false
	s.lastPos = -1
	s.loopGuard = now // SetPlayMode 成功即开始稳定计时（DlnaSession.cpp:278）
	s.commandAt = time.Time{}
	s.offline = 0
	start := s.pollStop == nil
	s.mu.Unlock()

	if start {
		s.startPoll()
	}
	s.emit()
	return nil
}

// Play starts/resumes playback.
func (s *Session) Play(ctx context.Context) error {
	s.mu.Lock()
	s.commandAt = s.clock()
	s.mu.Unlock()
	if _, err := s.dev.Action(ctx, s.av, "Play", []Arg{
		{Name: "InstanceID", Value: "0"}, {Name: "Speed", Value: "1"},
	}); err != nil {
		return err
	}
	s.mu.Lock()
	s.status.Playing = true
	s.endedFired = false
	s.mu.Unlock()
	s.emit()
	return nil
}

// Pause pauses playback.
func (s *Session) Pause(ctx context.Context) error {
	s.mu.Lock()
	s.commandAt = s.clock()
	s.mu.Unlock()
	if _, err := s.dev.Action(ctx, s.av, "Pause", []Arg{{Name: "InstanceID", Value: "0"}}); err != nil {
		return err
	}
	s.mu.Lock()
	s.status.Playing = false
	s.lastPos = -1
	s.mu.Unlock()
	s.emit()
	return nil
}

// Stop halts playback and drops the relay token; a later Play needs a fresh Load.
func (s *Session) Stop(ctx context.Context) error {
	s.mu.Lock()
	s.commandAt = s.clock()
	s.mu.Unlock()
	_, err := s.dev.Action(ctx, s.av, "Stop", []Arg{{Name: "InstanceID", Value: "0"}})
	s.mu.Lock()
	release := s.release
	s.release = nil
	s.uri = ""
	s.token = ""
	s.status.Loaded = false
	s.status.Playing = false
	s.status.Position = 0
	s.lastPos = -1
	s.loopGuard = time.Time{}
	s.mu.Unlock()
	if release != nil {
		release()
	}
	s.emit()
	return err
}

// Seek jumps to pos.
func (s *Session) Seek(ctx context.Context, pos time.Duration) error {
	s.mu.Lock()
	s.commandAt = s.clock()
	s.mu.Unlock()
	if _, err := s.dev.Action(ctx, s.av, "Seek", []Arg{
		{Name: "InstanceID", Value: "0"},
		{Name: "Unit", Value: "REL_TIME"},
		{Name: "Target", Value: formatTime(pos)},
	}); err != nil {
		return err
	}
	s.mu.Lock()
	s.status.Position = pos
	s.lastPos = pos
	s.loopGuard = s.clock() // Seek 成功后重新计稳定时间（DlnaSession.cpp:351）
	s.endedFired = false
	s.mu.Unlock()
	s.emit()
	return nil
}

// SetVolume sets the renderer master volume (0..100).
func (s *Session) SetVolume(ctx context.Context, v float64) error {
	if s.rc == nil {
		return nil
	}
	n := int(v + 0.5)
	if n < 0 {
		n = 0
	}
	if n > 100 {
		n = 100
	}
	if _, err := s.dev.Action(ctx, s.rc, "SetVolume", []Arg{
		{Name: "InstanceID", Value: "0"},
		{Name: "Channel", Value: "Master"},
		{Name: "DesiredVolume", Value: itoa(n)},
	}); err != nil {
		return err
	}
	s.mu.Lock()
	s.status.Volume = float64(n)
	s.mu.Unlock()
	s.emit()
	return nil
}

// Close stops polling, stops playback best-effort and releases the relay token.
func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.loading = false
	stopCh := s.pollStop
	doneCh := s.pollDone
	release := s.release
	s.release = nil
	s.uri = ""
	s.token = ""
	s.mu.Unlock()

	if release != nil {
		release()
	}
	if s.relay != nil {
		s.relay.SetOnExpired(nil)
	}
	if stopCh != nil {
		close(stopCh)
		if doneCh != nil {
			// 不永久阻塞：poll 通常在一个轮询周期内退出；若它正卡在 4s 的
			// SOAP 超时里，最多等一个安全余量，宁可放弃也不让 Close 挂死。
			select {
			case <-doneCh:
			case <-time.After(closePollWait):
			}
		}
	}
}

func (s *Session) startPoll() {
	s.mu.Lock()
	if s.pollStop != nil {
		s.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	s.pollStop = stop
	s.pollDone = done
	s.mu.Unlock()
	go s.pollLoop(stop, done)
}

func (s *Session) pollLoop(stop, done chan struct{}) {
	defer close(done)
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.pollOnce()
		}
	}
}

func (s *Session) pollOnce() {
	s.mu.Lock()
	uri := s.uri
	token := s.token
	loaded := s.status.Loaded
	closed := s.closed
	loading := s.loading
	s.mu.Unlock()
	if closed || loading || !loaded || uri == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	pos, err := s.dev.Action(ctx, s.av, "GetPositionInfo", []Arg{{Name: "InstanceID", Value: "0"}})
	if err != nil {
		s.markOffline()
		return
	}
	tr, terr := s.dev.Action(ctx, s.av, "GetTransportInfo", []Arg{{Name: "InstanceID", Value: "0"}})
	state := tr["CurrentTransportState"]
	playing := terr == nil && state == "PLAYING"

	now := s.clock()
	s.mu.Lock()
	// 网络请求期间可能已开始下一次 Load：此时 uri/token 已变，本次旧结果
	// 必须整体丢弃，不能用旧 TrackURI/时长/位置污染新状态。
	if s.closed || s.loading || s.token != token || s.uri != uri {
		s.mu.Unlock()
		return
	}
	trackURI := pos["TrackURI"]
	if trackURI != "" && token != "" && !strings.Contains(trackURI, token) {
		// Another controller took over the renderer (compare by our unique relay
		// token, so devices that re-encode the URL are not misread as a takeover).
		s.status.Playing = false
		s.status.Loaded = false
		s.uri = ""
		s.token = ""
		s.mu.Unlock()
		s.emit()
		return
	}
	position, _ := parseTime(pos["RelTime"])
	if d, err := parseTime(pos["TrackDuration"]); err == nil && d > 0 && d != s.status.Duration {
		s.status.Duration = d
	}
	// 传输命令后的 2.5s 内视为 pending：回卷与自然结束都不判定，避免
	// 用户 Seek 被旧位置/新位置的两拍轮询误判为循环回卷。
	pending := !s.commandAt.IsZero() && now.Sub(s.commandAt) < commandGrace
	// STOPPED 可能清空 URI 与 RelTime；只有当上一位置确实贴近终点时，
	// 才保留旧的 status.Position，真实 Seek 到 0 必须生效。
	reset := position == 0 && !playing && s.status.Duration > 0 &&
		s.status.Position >= s.status.Duration-endSlack
	if position >= 0 && !reset {
		s.status.Position = position
	}
	prev := s.lastPos
	if playing && !pending && position >= 0 {
		s.lastPos = position
	} else {
		s.lastPos = -1
	}
	stable := time.Duration(0)
	if !s.loopGuard.IsZero() {
		stable = now.Sub(s.loopGuard)
	}
	loopRestart := detectLoopRestart(prev, position, s.status.Duration, stable, playing)
	s.status.Playing = playing
	s.offline = 0
	if playing {
		s.seenPlay = true
	}
	ended := false
	if !pending && !playing && s.seenPlay && !s.endedFired && terr == nil &&
		(state == "STOPPED" || state == "NO_MEDIA_PRESENT" || state == "IDLE") &&
		s.status.Duration > 0 && s.status.Position >= s.status.Duration-endSlack {
		ended = true
		s.endedFired = true
	}
	// 设备单曲循环回卷（不报 STOPPED）：也当作一次自然结束，供上层续播。
	if !ended && !pending && loopRestart && s.seenPlay && !s.endedFired && s.status.Duration > 0 {
		ended = true
		s.endedFired = true
	}
	onEnded := s.onEnded
	s.mu.Unlock()

	s.emit()
	if ended && onEnded != nil {
		onEnded()
	}
}

// detectLoopRestart reports whether a playing renderer wrapped the position back
// to the start after being near the end — i.e. it looped the single track instead
// of stopping. Aligned with DlnaSession::loopRestart:
//
//	stable >= 10s, dur > 0, prev/pos >= 0;
//	prev >= dur (renderer counts past duration) && pos > dur && pos-dur > 10s; or
//	prev >= dur-15s && prev-pos >= 10s && pos <= 15s (short tracks: dur*30%).
//
// The caller skips this while a transport command is pending and resets the
// loop guard on Load/Seek, so a user seek from near-end to start does not fire.
func detectLoopRestart(prev, pos, dur, stable time.Duration, playing bool) bool {
	if !playing || stable < loopStable || dur <= 0 || prev < 0 || pos < 0 {
		return false
	}
	if prev >= dur && pos > dur && pos-dur > loopBackMin {
		return true
	}
	startSlack := loopStartSlack
	if dur < 50*time.Second {
		startSlack = dur * 3 / 10
	}
	return prev >= dur-loopEndWindow && prev-pos >= loopBackMin && pos <= startSlack
}

// markOffline marks a poll failure; after offlineLimit consecutive failures the
// session reports not-playing.
func (s *Session) markOffline() {
	s.mu.Lock()
	s.offline++
	hit := s.offline >= offlineLimit
	if hit {
		s.status.Playing = false
	}
	s.mu.Unlock()
	if hit {
		s.emit()
	}
}

func (s *Session) emit() {
	s.mu.Lock()
	fn := s.onState
	st := s.status
	s.mu.Unlock()
	if fn != nil {
		fn(st)
	}
}

// itoa is a tiny non-negative int formatter avoiding strconv allocation churn.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [4]byte
	i := len(buf)
	for n > 0 && i > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// lastPathSegment returns the token tail of a relay URL ("…/<token>").
func lastPathSegment(s string) string {
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		return s[i+1:]
	}
	return s
}
