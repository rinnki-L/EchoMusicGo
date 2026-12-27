package airplay

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestTimeToNTPRoundTrip(t *testing.T) {
	now := time.Unix(1_700_000_000, 123_456_789)
	got := ntpToTime(timeToNTP(now))
	diff := got.Sub(now)
	if diff < -time.Microsecond || diff > time.Microsecond {
		t.Fatalf("roundtrip diff=%v", diff)
	}
}

func TestBuildTimingResponse(t *testing.T) {
	req := make([]byte, 32)
	req[0] = 0x80
	req[1] = 0x80 | rtpTimingRequest
	binary.BigEndian.PutUint16(req[2:4], 9)
	binary.BigEndian.PutUint64(req[24:32], timeToNTP(time.Unix(100, 0)))
	recv := time.Unix(101, 0)
	send := time.Unix(102, 0)
	resp := buildTimingResponse(req, recv, send)
	if resp == nil || len(resp) != 32 || resp[1]&0x7F != rtpTimingResponse {
		t.Fatalf("resp=%v", resp)
	}
	if binary.BigEndian.Uint16(resp[2:4]) != 9 {
		t.Fatalf("seq=%d", binary.BigEndian.Uint16(resp[2:4]))
	}
	if binary.BigEndian.Uint64(resp[8:16]) != binary.BigEndian.Uint64(req[24:32]) {
		t.Fatal("origin not echoed")
	}
	if binary.BigEndian.Uint64(resp[16:24]) != timeToNTP(recv) ||
		binary.BigEndian.Uint64(resp[24:32]) != timeToNTP(send) {
		t.Fatal("receive/send timestamps wrong")
	}
}

func TestTimingServerResponds(t *testing.T) {
	srv, err := NewTimingServer()
	if err != nil {
		t.Fatalf("NewTimingServer: %v", err)
	}
	defer srv.Close()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	req := make([]byte, 32)
	req[0] = 0x80
	req[1] = 0x80 | rtpTimingRequest
	binary.BigEndian.PutUint16(req[2:4], 42)
	binary.BigEndian.PutUint64(req[24:32], timeToNTP(time.Now()))
	if _, err := conn.WriteToUDP(req, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: srv.Port()}); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 64)
	n, _, err := conn.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if n != 32 || buf[1]&0x7F != rtpTimingResponse {
		t.Fatalf("response len=%d pt=%d", n, buf[1]&0x7F)
	}
}

func TestBuildSyncPacket(t *testing.T) {
	pkt := buildSyncPacket(0x11223344, 0xAABBCCDD00112233, 5, true)
	if len(pkt) != 20 || pkt[0] != 0x90 || pkt[1] != 0xD4 {
		t.Fatalf("header=% x", pkt[:2])
	}
	if binary.BigEndian.Uint16(pkt[2:4]) != 5 ||
		binary.BigEndian.Uint32(pkt[4:8]) != 0x11223344 ||
		binary.BigEndian.Uint64(pkt[8:16]) != 0xAABBCCDD00112233 ||
		binary.BigEndian.Uint32(pkt[16:20]) != 0x11223344 {
		t.Fatalf("packet=% x", pkt)
	}
	regular := buildSyncPacket(1, 2, 6, false)
	if regular[0] != 0x80 {
		t.Fatalf("first byte=%#x", regular[0])
	}
}
