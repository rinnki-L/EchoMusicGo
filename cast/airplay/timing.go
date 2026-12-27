package airplay

// NTP 风格的 RAOP 时钟：
//   - TimingServer 监听一个 UDP 端口（在 SETUP 的 timing_port 声明），响应接收器
//     发来的 32 字节 timing request（RTP PT=82），回 PT=83 的 receive/send 时间。
//   - 同步包 20 字节（PT=84）每秒发一次，把当前 RTP 时间戳映射到本机 NTP 墙钟。

import (
	"encoding/binary"
	"net"
	"sync"
	"time"
)

const (
	rtpTimingRequest  = 82
	rtpTimingResponse = 83
	rtpSync           = 84
)

const ntpEpochOffset = 2208988800 // seconds between 1900-01-01 and 1970-01-01

// timeToNTP converts a Unix time to 64-bit NTP fixed-point.
func timeToNTP(t time.Time) uint64 {
	sec := uint64(t.Unix() + ntpEpochOffset)
	frac := uint64(t.Nanosecond()) * (1 << 32) / 1e9
	return sec<<32 | frac
}

// ntpToTime converts a 64-bit NTP timestamp back to Unix time.
func ntpToTime(v uint64) time.Time {
	sec := int64(v>>32) - ntpEpochOffset
	frac := int64(v & 0xFFFFFFFF)
	nsec := frac * 1e9 >> 32
	return time.Unix(sec, nsec)
}

// buildTimingResponse builds the 32-byte response for one timing request.
func buildTimingResponse(req []byte, receive, send time.Time) []byte {
	if len(req) < 32 {
		return nil
	}
	out := make([]byte, 32)
	out[0] = 0x80
	out[1] = 0x80 | rtpTimingResponse
	copy(out[2:4], req[2:4])    // sequence
	copy(out[8:16], req[24:32]) // origin = requester's transmit
	binary.BigEndian.PutUint64(out[16:24], timeToNTP(receive))
	binary.BigEndian.PutUint64(out[24:32], timeToNTP(send))
	return out
}

// TimingServer responds to receiver timing requests.
type TimingServer struct {
	conn *net.UDPConn
	port int
	stop chan struct{}
	wg   sync.WaitGroup
}

// NewTimingServer binds an ephemeral UDP port and starts answering requests.
func NewTimingServer() (*TimingServer, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, err
	}
	s := &TimingServer{conn: conn, port: conn.LocalAddr().(*net.UDPAddr).Port, stop: make(chan struct{})}
	s.wg.Add(1)
	go s.loop()
	return s, nil
}

// Port is the local UDP port to advertise in SETUP.
func (s *TimingServer) Port() int { return s.port }

// Close stops the listener. Idempotent.
func (s *TimingServer) Close() {
	if s == nil {
		return
	}
	select {
	case <-s.stop:
		return
	default:
		close(s.stop)
	}
	_ = s.conn.Close()
	s.wg.Wait()
}

func (s *TimingServer) loop() {
	defer s.wg.Done()
	buf := make([]byte, 64)
	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(time.Second))
		n, addr, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-s.stop:
				return
			default:
				continue
			}
		}
		if n < 32 || buf[1]&0x7F != rtpTimingRequest {
			continue
		}
		recv := time.Now()
		resp := buildTimingResponse(buf[:n], recv, time.Now())
		if resp != nil {
			_, _ = s.conn.WriteToUDP(resp, addr)
		}
	}
}

// buildSyncPacket builds owntone's 20-byte RAOP sync packet:
//
//	byte 0: 0x90 for first sync, then 0x80
//	byte 1: 0xd4 (marker | PT 84)
//	bytes 2-3: sync sequence
//	bytes 4-7: RTP timestamp
//	bytes 8-15: NTP timestamp
//	bytes 16-19: RTP timestamp
func buildSyncPacket(rtpTimestamp uint32, ntpTimestamp uint64, sequence uint16, first bool) []byte {
	p := make([]byte, 20)
	if first {
		p[0] = 0x90
	} else {
		p[0] = 0x80
	}
	p[1] = 0x80 | rtpSync
	binary.BigEndian.PutUint16(p[2:4], sequence)
	binary.BigEndian.PutUint32(p[4:8], rtpTimestamp)
	binary.BigEndian.PutUint64(p[8:16], ntpTimestamp)
	binary.BigEndian.PutUint32(p[16:20], rtpTimestamp)
	return p
}
