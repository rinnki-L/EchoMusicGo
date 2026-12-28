package airplay

// RTP 音频发送：每 352 帧（约 7.98ms）编码一帧 ALAC，打 12 字节 RTP 头后发到
// 接收器 SETUP 返回的 server_port；每秒发一个 20 字节 sync 包（PT=84）把 RTP
// 时间戳映射到本机 NTP 墙钟。接收器在 control_port 发 PT=85 重传请求时，从
// 512 包历史里取回原包，按 PT=86 响应。

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	rtpAudioRealtime   = 96
	rtpRetransmitReq   = 85
	rtpRetransmitReply = 86
	packetHistorySize  = 512
)

// Streamer sends ALAC/RTP audio for one session.
type Streamer struct {
	cfg StreamConfig
	src *PCMSource
	enc *ALACEncoder

	dataConn *net.UDPConn
	stop     chan struct{}
	done     chan struct{}
	started  bool

	mu          sync.Mutex
	paused      bool
	seq         uint16
	timestamp   uint32
	ssrc        uint32
	lastSyncTS  uint32
	syncSeq     uint16
	firstSync   bool
	firstPacket bool
	history     [packetHistorySize][]byte
	packets     uint64
	lastErr     error

	closeOnce sync.Once
}

// NewStreamer creates a sender for cfg. Start binds the data socket and begins
// pacing packets.
func NewStreamer(cfg StreamConfig, src *PCMSource) (*Streamer, error) {
	if cfg.ServerAddr == nil || cfg.ServerAddr.Port == 0 {
		return nil, errors.New("airplay: 缺少音频目的端口")
	}
	if src == nil {
		src = NewPCMSource()
	}
	return &Streamer{
		cfg:         cfg,
		src:         src,
		enc:         NewALACEncoder(),
		stop:        make(chan struct{}),
		done:        make(chan struct{}),
		ssrc:        randomUint32(),
		syncSeq:     0,
		firstPacket: true,
	}, nil
}

// Start binds an ephemeral UDP socket and starts the send loop.
func (s *Streamer) Start() error {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return fmt.Errorf("airplay: 无法绑定 RTP socket: %w", err)
	}
	s.dataConn = conn
	s.mu.Lock()
	s.started = true
	s.mu.Unlock()
	go s.loop()
	return nil
}

// Close stops the loop and closes the data socket.
func (s *Streamer) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		started := s.started
		s.mu.Unlock()
		close(s.stop)
		if started {
			<-s.done
		}
		if s.dataConn != nil {
			_ = s.dataConn.Close()
		}
	})
}

// SetPaused stops/resumes RTP transmission. On resume the queued PCM is
// dropped so playback continues at the live position instead of replaying.
func (s *Streamer) SetPaused(paused bool) {
	s.mu.Lock()
	if paused && !s.paused {
		s.src.Clear()
	}
	s.paused = paused
	s.mu.Unlock()
	if !paused {
		s.src.Clear()
	}
}

// ResetSync marks the next audio packet as the first after a FLUSH and forces
// a fresh sync packet. Mirrors upstream RaopConnection::pause calling
// Streamer::reset_after_flush (first_packet_sent=false, sync state cleared).
func (s *Streamer) ResetSync() {
	s.mu.Lock()
	s.firstSync = false
	s.lastSyncTS = 0
	s.firstPacket = true
	s.mu.Unlock()
}

// PacketsSent reports audio packets sent.
func (s *Streamer) PacketsSent() uint64 { return atomic.LoadUint64(&s.packets) }

// LastError reports the last fatal send error, if any.
func (s *Streamer) LastError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastErr
}

func (s *Streamer) loop() {
	defer close(s.done)
	const frameSamples = ALACFrameSize * 2
	frameDuration := time.Second * ALACFrameSize / ALACSampleRate
	frame := make([]int16, frameSamples)

	// Give the decoder a small head start so the first packets are not all
	// silence; do not block forever when the player is paused.
	deadline := time.Now().Add(500 * time.Millisecond)
	for s.src.BufferedFrames() < ALACFrameSize && time.Now().Before(deadline) {
		select {
		case <-s.stop:
			return
		case <-time.After(10 * time.Millisecond):
		}
	}

	next := time.Now()
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		s.mu.Lock()
		paused := s.paused
		s.mu.Unlock()
		if paused {
			select {
			case <-s.stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
			next = time.Now()
			continue
		}

		for i := range frame {
			frame[i] = 0
		}
		_ = s.src.ReadFrame(frame)
		packet, err := s.enc.Encode(frame)
		if err != nil {
			s.fail(err)
			return
		}
		if s.cfg.Encrypted {
			packet = encryptRAOPPayload(s.cfg.AESKey, s.cfg.AESIV, packet)
		}
		s.mu.Lock()
		ts := s.timestamp
		seq := s.seq
		marker := s.firstPacket
		needSync := !s.firstSync || ts-s.lastSyncTS >= ALACSampleRate
		if needSync {
			s.firstSync = true
			s.lastSyncTS = ts
		}
		s.firstPacket = false
		s.mu.Unlock()

		if needSync {
			ntp := timeToNTP(time.Now())
			s.mu.Lock()
			syncSeq := s.syncSeq
			s.syncSeq++
			s.mu.Unlock()
			sync := buildSyncPacket(ts, ntp, syncSeq, syncSeq == 0)
			dest := s.cfg.ControlAddr
			if dest == nil || dest.Port == 0 {
				dest = s.cfg.ServerAddr
			}
			writer := s.cfg.ControlConn
			if writer != nil {
				_, _ = writer.WriteToUDP(sync, dest)
			} else if s.dataConn != nil {
				_, _ = s.dataConn.WriteToUDP(sync, dest)
			}
		}

		wire := buildRTPPacket(rtpAudioRealtime, seq, ts, s.ssrc, marker, packet)
		s.mu.Lock()
		idx := int(seq) % packetHistorySize
		s.history[idx] = append([]byte(nil), wire...)
		s.seq++
		s.timestamp += ALACFrameSize
		s.mu.Unlock()

		if _, err := s.dataConn.WriteToUDP(wire, s.cfg.ServerAddr); err != nil {
			s.fail(fmt.Errorf("airplay: RTP 发送失败: %w", err))
			return
		}
		atomic.AddUint64(&s.packets, 1)

		next = next.Add(frameDuration)
		delay := time.Until(next)
		if delay > 0 {
			select {
			case <-s.stop:
				return
			case <-time.After(delay):
			}
		} else if delay < -2*frameDuration {
			// We fell far behind (e.g. host sleep); resync rather than burst.
			next = time.Now()
		}
	}
}

func (s *Streamer) fail(err error) {
	s.mu.Lock()
	s.lastErr = err
	s.mu.Unlock()
}

func buildRTPPacket(payloadType uint8, seq uint16, ts uint32, ssrc uint32, marker bool, payload []byte) []byte {
	out := make([]byte, 12+len(payload))
	out[0] = 0x80
	out[1] = payloadType & 0x7F
	if marker {
		out[1] |= 0x80
	}
	binary.BigEndian.PutUint16(out[2:4], seq)
	binary.BigEndian.PutUint32(out[4:8], ts)
	binary.BigEndian.PutUint32(out[8:12], ssrc)
	copy(out[12:], payload)
	return out
}

// HandleRetransmit answers one RTP retransmit request (PT=85). Malformed
// requests are ignored; at most 64 packets are resent per request.
func (s *Streamer) HandleRetransmit(req []byte, from *net.UDPAddr) {
	if len(req) < 12 || req[1]&0x7F != rtpRetransmitReq || from == nil {
		return
	}
	first := binary.BigEndian.Uint16(req[8:10])
	count := int(binary.BigEndian.Uint16(req[10:12]))
	if count > 64 {
		count = 64
	}
	s.mu.Lock()
	packets := make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		seq := first + uint16(i)
		p := s.history[int(seq)%packetHistorySize]
		if p == nil || len(p) < 4 || binary.BigEndian.Uint16(p[2:4]) != seq {
			continue
		}
		resp := make([]byte, 4+len(p))
		resp[0] = 0x80
		resp[1] = 0x80 | rtpRetransmitReply
		resp[2], resp[3] = p[2], p[3]
		copy(resp[4:], p)
		packets = append(packets, resp)
	}
	writer := s.cfg.ControlConn
	s.mu.Unlock()
	for _, p := range packets {
		if writer != nil {
			_, _ = writer.WriteToUDP(p, from)
		} else if s.dataConn != nil {
			_, _ = s.dataConn.WriteToUDP(p, from)
		}
	}
}
