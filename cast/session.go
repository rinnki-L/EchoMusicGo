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
	// loopBackSlack：判定「设备单曲循环回卷」时，新位置须小于该值且上一位置
	// 已贴近终点（DlnaSession::loopRestart）。部分渲染器不报 STOPPED 而是把
	// 同一曲循环重来，这时靠位置回卷识别一次自然结束，供上层续播。
	loopBackSlack = 3 * time.Second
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

	mu         sync.Mutex
	uri        string
	token      string
	release    func()
	status     Status
	onState    func(Status)
	onEnded    func()
	onExpired  func()
	sinkProto  string
	endedFired bool
	seenPlay   bool
	lastPos    time.Duration
	offline    int
	closed     bool
	pollStop   chan struct{}
	pollDone   chan struct{}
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
	return &Session{dev: dev, av: av, rc: dev.RenderingControl(), relay: relay, status: Status{Volume: -1}}, nil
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
	oldRelease := s.release
	s.release = nil
	s.mu.Unlock()
	if oldRelease != nil {
		oldRelease()
	}

	mediaURL, release := s.relay.Register(src)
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
		release()
		return err
	}
	if _, err := s.dev.Action(ctx, s.av, "SetPlayMode", []Arg{
		{Name: "InstanceID", Value: "0"},
		{Name: "NewPlayMode", Value: "NORMAL"},
	}); err != nil {
		release()
		return err
	}

	s.mu.Lock()
	s.uri = mediaURL
	s.token = lastPathSegment(mediaURL)
	s.release = release
	s.status = Status{Loaded: true, Duration: m.Duration, Volume: s.status.Volume}
	s.endedFired = false
	s.seenPlay = false
	s.lastPos = 0
	s.offline = 0
	start := s.pollStop == nil
	s.mu.Unlock()

	// 源过期（401/403/410）时，仅当命中的是当前 token 才通知上层重载，避免
	// 旧 token 的迟到回调误触发。
	tok := lastPathSegment(mediaURL)
	if s.relay != nil {
		s.relay.SetOnExpired(func(t string) {
			if t != tok {
				return
			}
			s.mu.Lock()
			cb := s.onExpired
			cur := s.token
			s.mu.Unlock()
			if t == cur && cb != nil {
				cb()
			}
		})
	}

	if start {
		s.startPoll()
	}
	s.emit()
	return nil
}

// Play starts/resumes playback.
func (s *Session) Play(ctx context.Context) error {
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
	if _, err := s.dev.Action(ctx, s.av, "Pause", []Arg{{Name: "InstanceID", Value: "0"}}); err != nil {
		return err
	}
	s.mu.Lock()
	s.status.Playing = false
	s.mu.Unlock()
	s.emit()
	return nil
}

// Stop halts playback and drops the relay token; a later Play needs a fresh Load.
func (s *Session) Stop(ctx context.Context) error {
	_, err := s.dev.Action(ctx, s.av, "Stop", []Arg{{Name: "InstanceID", Value: "0"}})
	s.mu.Lock()
	release := s.release
	s.release = nil
	s.uri = ""
	s.token = ""
	s.status.Loaded = false
	s.status.Playing = false
	s.status.Position = 0
	s.mu.Unlock()
	if release != nil {
		release()
	}
	s.emit()
	return err
}

// Seek jumps to pos.
func (s *Session) Seek(ctx context.Context, pos time.Duration) error {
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
	s.mu.Unlock()
	if closed || !loaded || uri == "" {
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

	trackURI := pos["TrackURI"]
	if trackURI != "" && token != "" && !strings.Contains(trackURI, token) {
		// Another controller took over the renderer (compare by our unique relay
		// token, so devices that re-encode the URL are not misread as a takeover).
		s.mu.Lock()
		s.status.Playing = false
		s.status.Loaded = false
		s.uri = ""
		s.token = ""
		s.mu.Unlock()
		s.emit()
		return
	}
	position, _ := parseTime(pos["RelTime"])
	if d, err := parseTime(pos["TrackDuration"]); err == nil && d > 0 {
		s.mu.Lock()
		if s.status.Duration <= 0 {
			s.status.Duration = d
		}
		s.mu.Unlock()
	}

	s.mu.Lock()
	prev := s.lastPos
	loopRestart := detectLoopRestart(prev, position, s.status.Duration, playing)
	if position >= 0 {
		s.status.Position = position
		if playing {
			s.lastPos = position
		}
	}
	s.status.Playing = playing
	s.offline = 0
	if playing {
		s.seenPlay = true
	}
	ended := false
	if !playing && s.seenPlay && !s.endedFired && terr == nil &&
		(state == "STOPPED" || state == "NO_MEDIA_PRESENT" || state == "IDLE") &&
		s.status.Duration > 0 && s.lastPos >= s.status.Duration-endSlack {
		ended = true
		s.endedFired = true
	}
	// 设备单曲循环回卷（不报 STOPPED）：也当作一次自然结束，供上层续播。
	if !ended && loopRestart && s.seenPlay && !s.endedFired && s.status.Duration > 0 {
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
// of stopping. Used to synthesize one natural-end so the queue advances
// (DlnaSession::loopRestart). A user seek from near-end to near-start may also
// match; firing onEnded once for it is harmless.
func detectLoopRestart(prev, pos, dur time.Duration, playing bool) bool {
	if !playing || dur <= 0 || prev <= 0 || pos < 0 {
		return false
	}
	if prev < dur-endSlack { // 上一位置还不够贴近终点
		return false
	}
	if pos > loopBackSlack { // 新位置不在开头附近
		return false
	}
	return pos+loopBackSlack < prev // 明确回卷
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
