package airplay

// RAOP（AirPlay 1）会话状态机：
//
//	Disconnected → Connected(OPTIONS) → Announced(ANNOUNCE)
//	→ Setup(SETUP) → Playing(RECORD) ⇄ Paused(FLUSH)
//	→ TearingDown(TEARDOWN) → Closed
//
// 传输是明文 RTSP over TCP；音频走 RTP/UDP，时钟由 TimingServer 响应接收器的
// NTP 请求。设备广告 et=1 时 ANNOUNCE 带 RSA-OAEP 包裹的 AES 密钥，音频用
// AES-128-CBC 逐包加密；et=0/缺省走明文。FairPlay-only 设备在 Open 前拒绝。

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// ErrUnsupported means the device has no RAOP endpoint (AirPlay 2 only).
	ErrUnsupported = errors.New("airplay: 设备不支持 AirPlay 1/RAOP（Phase1 仅支持 RAOP）")
	// ErrFairPlay means the receiver advertises only FairPlay encryption.
	ErrFairPlay = errors.New("airplay: 设备需要 FairPlay 加密，Phase1 不支持")
	// ErrPasswordRequired means the receiver answered 401 and no pass was provided.
	ErrPasswordRequired = errors.New("airplay: 设备要求密码（Phase1 没有密码输入）")
	// ErrHandshake means an RTSP step returned an unexpected status.
	ErrHandshake = errors.New("airplay: RAOP 握手失败")
	// ErrNotConnected means the session is not in a state that allows the call.
	ErrNotConnected = errors.New("airplay: 会话未连接")
)

// SessionState is the RAOP lifecycle state.
type SessionState int

const (
	StateDisconnected SessionState = iota
	StateConnected
	StateAnnounced
	StateSetup
	StatePlaying
	StatePaused
	StateTearingDown
	StateClosed
)

func (s SessionState) String() string {
	switch s {
	case StateDisconnected:
		return "disconnected"
	case StateConnected:
		return "connected"
	case StateAnnounced:
		return "announced"
	case StateSetup:
		return "setup"
	case StatePlaying:
		return "playing"
	case StatePaused:
		return "paused"
	case StateTearingDown:
		return "tearing-down"
	case StateClosed:
		return "closed"
	}
	return "unknown"
}

// RaopPorts are the receiver's UDP ports from the SETUP Transport header.
type RaopPorts struct {
	ServerPort  uint16
	ControlPort uint16
	TimingPort  uint16
}

// Session is one RAOP connection to a receiver.
type Session struct {
	dev Device

	mu        sync.Mutex
	reqMu     sync.Mutex
	conn      net.Conn
	br        *bufio.Reader
	cseq      uint32
	state     SessionState
	sessionID string

	streamID uint32
	aesKey   [16]byte
	aesIV    [16]byte
	useRSA   bool

	timing      *TimingServer
	controlConn *net.UDPConn
	controlStop chan struct{}
	controlWG   sync.WaitGroup
	ports       RaopPorts

	pass         string
	clientID     string
	onRetransmit func([]byte, *net.UDPAddr)
	closeOnce    sync.Once
}

// NewSession creates a disconnected RAOP session for dev.
func NewSession(dev Device) *Session {
	s := &Session{dev: dev, state: StateDisconnected}
	s.streamID = randomUint32()
	s.clientID = randomMAC()
	_, _ = rand.Read(s.aesKey[:])
	_, _ = rand.Read(s.aesIV[:])
	return s
}

// SetPassword sets the digest-auth pass used if a receiver answers 401.
func (s *Session) SetPassword(pass string) { s.pass = pass }

// Device returns the receiver this session targets.
func (s *Session) Device() Device { return s.dev }

// State returns the current lifecycle state.
func (s *Session) State() SessionState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Ports returns negotiated receiver ports.
func (s *Session) Ports() RaopPorts {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ports
}

// SetRetransmitHandler installs the callback for RTP retransmit requests
// (payload type 85) received on the declared control port.
func (s *Session) SetRetransmitHandler(fn func([]byte, *net.UDPAddr)) {
	s.mu.Lock()
	s.onRetransmit = fn
	s.mu.Unlock()
}

// Open performs OPTIONS → ANNOUNCE → SETUP → RECORD.
func (s *Session) Open(ctx context.Context) error {
	if ok, reason := s.dev.SupportsPhase1(); !ok {
		if strings.Contains(reason, "FairPlay") {
			return ErrFairPlay
		}
		return fmt.Errorf("%w: %s", ErrUnsupported, reason)
	}
	if s.dev.RequiresPassword && s.pass == "" {
		return ErrPasswordRequired
	}
	ip := s.dev.BestAddress()
	if ip == nil {
		return errors.New("airplay: 设备没有可用地址")
	}
	port := s.dev.RTSPPort()
	if port <= 0 {
		return ErrUnsupported
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("airplay: 无法连接设备: %w", err)
	}
	s.mu.Lock()
	s.conn = conn
	s.br = bufio.NewReaderSize(conn, 16<<10)
	s.state = StateConnected
	s.mu.Unlock()

	if err := s.options(ctx); err != nil {
		s.closeTransport()
		return err
	}
	if err := s.prepareMediaPorts(); err != nil {
		s.closeTransport()
		return err
	}
	if err := s.announce(ctx); err != nil {
		s.closeTransport()
		return err
	}
	if err := s.setup(ctx); err != nil {
		s.closeTransport()
		return err
	}
	if err := s.record(ctx); err != nil {
		s.closeTransport()
		return err
	}
	return nil
}

func (s *Session) options(ctx context.Context) error {
	challengeBytes := make([]byte, 16)
	_, _ = rand.Read(challengeBytes)
	challenge := base64.RawStdEncoding.EncodeToString(challengeBytes)
	req := newRTSPRequest("OPTIONS", "*")
	req.header("Apple-Challenge", challenge)
	req.header("User-Agent", "AirPlay/745.83")
	req.header("Client-Instance", strings.ReplaceAll(s.clientID, ":", ""))
	req.header("DACP-ID", strings.ReplaceAll(s.clientID, ":", ""))
	resp, err := s.sendAuthenticated(ctx, req)
	if err != nil {
		return err
	}
	if resp.status < 200 || resp.status >= 300 {
		return fmt.Errorf("%w: OPTIONS 返回 %d", ErrHandshake, resp.status)
	}
	return nil
}

func (s *Session) prepareMediaPorts() error {
	timing, err := NewTimingServer()
	if err != nil {
		return fmt.Errorf("airplay: 无法绑定 timing 端口: %w", err)
	}
	control, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		timing.Close()
		return fmt.Errorf("airplay: 无法绑定 control 端口: %w", err)
	}
	s.mu.Lock()
	s.timing = timing
	s.controlConn = control
	s.controlStop = make(chan struct{})
	s.useRSA = s.dev.SupportsRSA()
	stop := s.controlStop
	s.mu.Unlock()
	s.controlWG.Add(1)
	go s.controlLoop(control, stop)
	return nil
}

func (s *Session) controlLoop(conn *net.UDPConn, stop chan struct{}) {
	defer s.controlWG.Done()
	buf := make([]byte, 2048)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-stop:
				return
			default:
				continue
			}
		}
		if n >= 12 && buf[1]&0x7F == 85 {
			s.mu.Lock()
			fn := s.onRetransmit
			s.mu.Unlock()
			if fn != nil {
				fn(append([]byte(nil), buf[:n]...), addr)
			}
		}
	}
}

func (s *Session) announce(ctx context.Context) error {
	s.mu.Lock()
	dev := s.dev
	streamID := s.streamID
	aesKey := s.aesKey
	aesIV := s.aesIV
	useRSA := s.useRSA
	conn := s.conn
	s.mu.Unlock()
	localIP := localIPOf(conn)
	remoteIP := dev.BestAddress().String()
	var rsaKey []byte
	if useRSA {
		var err error
		rsaKey, err = encryptAESKey(aesKey)
		if err != nil {
			return err
		}
	}
	sdp := buildSDP(sdpConfig{
		StreamID:       streamID,
		LocalIP:        localIP,
		RemoteIP:       remoteIP,
		FrameSize:      ALACFrameSize,
		BitDepth:       16,
		SampleRate:     ALACSampleRate,
		Channels:       2,
		LatencySamples: 11025,
		RSAKey:         rsaKey,
		AESIV:          aesIV[:],
	})
	req := newRTSPRequest("ANNOUNCE", s.requestURI())
	req.header("Content-Type", "application/sdp")
	req.header("User-Agent", "AirPlay/745.83")
	req.body = sdp
	resp, err := s.sendAuthenticated(ctx, req)
	if err != nil {
		return err
	}
	if resp.status != 200 {
		return fmt.Errorf("%w: ANNOUNCE 返回 %d", ErrHandshake, resp.status)
	}
	s.setState(StateAnnounced)
	return nil
}

func (s *Session) setup(ctx context.Context) error {
	s.mu.Lock()
	controlPort := 0
	if s.controlConn != nil {
		controlPort = s.controlConn.LocalAddr().(*net.UDPAddr).Port
	}
	timingPort := 0
	if s.timing != nil {
		timingPort = s.timing.Port()
	}
	s.mu.Unlock()
	transport := fmt.Sprintf("RTP/AVP/UDP;unicast;interleaved=0-1;mode=record;control_port=%d;timing_port=%d", controlPort, timingPort)
	req := newRTSPRequest("SETUP", s.requestURI())
	req.header("Transport", transport)
	req.header("User-Agent", "AirPlay/745.83")
	resp, err := s.sendAuthenticated(ctx, req)
	if err != nil {
		return err
	}
	if resp.status != 200 {
		return fmt.Errorf("%w: SETUP 返回 %d", ErrHandshake, resp.status)
	}
	tv := resp.header("Transport")
	if tv == "" {
		return errors.New("airplay: SETUP 响应缺少 Transport")
	}
	ports, err := parseTransportHeader(tv)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.ports = ports
	if sid := resp.header("Session"); sid != "" {
		s.sessionID = sid
	} else {
		s.sessionID = "1"
	}
	s.state = StateSetup
	s.mu.Unlock()
	return nil
}

func (s *Session) record(ctx context.Context) error {
	resp, err := s.sendAuthenticated(ctx, s.recordRequest())
	if err != nil {
		return err
	}
	if resp.status != 200 {
		return fmt.Errorf("%w: RECORD 返回 %d", ErrHandshake, resp.status)
	}
	s.setState(StatePlaying)
	return nil
}

func (s *Session) recordRequest() *rtspRequest {
	req := newRTSPRequest("RECORD", s.requestURI())
	req.header("X-Apple-ProtocolVersion", "1")
	req.header("Range", "npt=0-")
	req.header("RTP-Info", "seq=0;rtptime=0")
	s.mu.Lock()
	if s.sessionID != "" {
		req.header("Session", s.sessionID)
	}
	s.mu.Unlock()
	return req
}

// Pause sends FLUSH and moves to Paused.
func (s *Session) Pause(ctx context.Context) error {
	if s.State() != StatePlaying {
		return fmt.Errorf("%w: 当前状态 %s", ErrNotConnected, s.State())
	}
	req := newRTSPRequest("FLUSH", s.requestURI())
	s.mu.Lock()
	if s.sessionID != "" {
		req.header("Session", s.sessionID)
	}
	s.mu.Unlock()
	resp, err := s.sendAuthenticated(ctx, req)
	if err != nil {
		return err
	}
	if resp.status != 200 {
		return fmt.Errorf("%w: FLUSH 返回 %d", ErrHandshake, resp.status)
	}
	s.setState(StatePaused)
	return nil
}

// Resume sends RECORD again after a FLUSH.
func (s *Session) Resume(ctx context.Context) error {
	if s.State() != StatePaused {
		return fmt.Errorf("%w: 当前状态 %s", ErrNotConnected, s.State())
	}
	resp, err := s.sendAuthenticated(ctx, s.recordRequest())
	if err != nil {
		return err
	}
	if resp.status != 200 {
		return fmt.Errorf("%w: RECORD 返回 %d", ErrHandshake, resp.status)
	}
	s.setState(StatePlaying)
	return nil
}

// SetVolume sends volume in dB (-144 = mute) via SET_PARAMETER text/parameters.
func (s *Session) SetVolume(ctx context.Context, volume float64) error {
	if volume < 0 {
		volume = 0
	}
	if volume > 1 {
		volume = 1
	}
	db := 0.0
	if volume <= 0 {
		db = -144
	} else if volume < 1 {
		db = 20 * math.Log10(volume)
	}
	body := []byte(fmt.Sprintf("volume: %.2f\r\n", db))
	req := newRTSPRequest("SET_PARAMETER", s.requestURI())
	req.header("Content-Type", "text/parameters")
	s.mu.Lock()
	if s.sessionID != "" {
		req.header("Session", s.sessionID)
	}
	s.mu.Unlock()
	req.body = body
	resp, err := s.sendAuthenticated(ctx, req)
	if err != nil {
		return err
	}
	if resp.status != 200 {
		return fmt.Errorf("%w: SET_PARAMETER 返回 %d", ErrHandshake, resp.status)
	}
	return nil
}

// Teardown sends TEARDOWN and closes the transport.
func (s *Session) Teardown(ctx context.Context) error {
	if s.State() == StateClosed || s.State() == StateDisconnected {
		return nil
	}
	s.setState(StateTearingDown)
	req := newRTSPRequest("TEARDOWN", s.requestURI())
	s.mu.Lock()
	if s.sessionID != "" {
		req.header("Session", s.sessionID)
	}
	s.mu.Unlock()
	_, _ = s.send(ctx, req)
	s.Close()
	return nil
}

// Close closes sockets without waiting for a TEARDOWN response. It is
// idempotent; Teardown should be preferred for a graceful stop.
func (s *Session) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		state := s.state
		s.state = StateClosed
		controlConn := s.controlConn
		controlStop := s.controlStop
		timing := s.timing
		s.controlConn = nil
		s.timing = nil
		s.mu.Unlock()
		if state == StatePlaying || state == StatePaused || state == StateSetup || state == StateAnnounced {
			// best-effort TEARDOWN without a live ctx; short deadline.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			req := newRTSPRequest("TEARDOWN", s.requestURI())
			s.mu.Lock()
			if s.sessionID != "" {
				req.header("Session", s.sessionID)
			}
			s.mu.Unlock()
			_, _ = s.send(ctx, req)
			cancel()
		}
		if controlStop != nil {
			close(controlStop)
		}
		if controlConn != nil {
			_ = controlConn.Close()
		}
		s.controlWG.Wait()
		if timing != nil {
			timing.Close()
		}
		s.closeTransport()
	})
}

func (s *Session) closeTransport() {
	s.mu.Lock()
	conn := s.conn
	s.conn = nil
	s.state = StateClosed
	s.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

func (s *Session) sendAuthenticated(ctx context.Context, req *rtspRequest) (*rtspResponse, error) {
	resp, err := s.send(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp.status != 401 {
		return resp, nil
	}
	if s.pass == "" {
		return resp, ErrPasswordRequired
	}
	auth := digestAuthorization("", s.pass, req.method, req.uri, resp.header("WWW-Authenticate"))
	if auth == "" {
		return resp, ErrPasswordRequired
	}
	retry := req.clone()
	retry.header("Authorization", auth)
	return s.send(ctx, retry)
}

func (s *Session) send(ctx context.Context, req *rtspRequest) (*rtspResponse, error) {
	s.reqMu.Lock()
	defer s.reqMu.Unlock()
	s.mu.Lock()
	conn := s.conn
	br := s.br
	if conn == nil || br == nil {
		s.mu.Unlock()
		return nil, ErrNotConnected
	}
	s.cseq++
	cseq := s.cseq
	s.mu.Unlock()

	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(req.serialize(cseq)); err != nil {
		return nil, fmt.Errorf("airplay: RTSP 发送失败: %w", err)
	}
	resp, err := readRTSPResponse(br)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func (s *Session) requestURI() string {
	host := s.dev.BestAddress().String()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return fmt.Sprintf("rtsp://%s/%d", host, s.streamID)
}

func (s *Session) setState(st SessionState) {
	s.mu.Lock()
	s.state = st
	s.mu.Unlock()
}

// StreamConfig is the immutable audio-send configuration handed to Streamer.
type StreamConfig struct {
	ServerAddr  *net.UDPAddr
	ControlAddr *net.UDPAddr
	ControlConn *net.UDPConn
	AESKey      [16]byte
	AESIV       [16]byte
	Encrypted   bool
}

// AudioConfig returns the UDP destinations and encryption keys for the
// negotiated session. Valid from StateSetup onwards.
func (s *Session) AudioConfig() (StreamConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateSetup && s.state != StatePlaying && s.state != StatePaused {
		return StreamConfig{}, ErrNotConnected
	}
	ip := s.dev.BestAddress()
	if ip == nil || s.ports.ServerPort == 0 {
		return StreamConfig{}, errors.New("airplay: 缺少 SETUP 端口")
	}
	cfg := StreamConfig{
		ServerAddr:  &net.UDPAddr{IP: ip, Port: int(s.ports.ServerPort)},
		ControlAddr: &net.UDPAddr{IP: ip, Port: int(s.ports.ControlPort)},
		ControlConn: s.controlConn,
		AESKey:      s.aesKey,
		AESIV:       s.aesIV,
		Encrypted:   s.useRSA,
	}
	return cfg, nil
}

func localIPOf(conn net.Conn) string {
	if conn == nil {
		return "0.0.0.0"
	}
	if a, ok := conn.LocalAddr().(*net.TCPAddr); ok && a.IP != nil {
		return a.IP.String()
	}
	host, _, err := net.SplitHostPort(conn.LocalAddr().String())
	if err == nil {
		return host
	}
	return "0.0.0.0"
}

func randomMAC() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	b[0] &^= 0x01 // unicast
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
}

func randomUint32() uint32 {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}
