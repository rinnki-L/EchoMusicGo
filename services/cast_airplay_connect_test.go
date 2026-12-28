package services

// AirPlay 连接编排测试：用本机假 RTSP 服务器验证「已有播放源不重新起播」与
// 初始音量 SET_PARAMETER，不接触真实设备。

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"probe/cast/airplay"
	"probe/domain"
)

type fakeAirPlayRTSP struct {
	ln net.Listener

	mu      sync.Mutex
	methods []string
	bodies  []string
}

func startFakeAirPlayRTSP(t *testing.T) *fakeAirPlayRTSP {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeAirPlayRTSP{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f
}

func (f *fakeAirPlayRTSP) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func (f *fakeAirPlayRTSP) serve(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		parts := strings.SplitN(line, " ", 3)
		if len(parts) < 2 {
			return
		}
		method := parts[0]
		headers := make(map[string]string)
		for {
			line, err = br.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			if i := strings.IndexByte(line, ':'); i > 0 {
				headers[strings.ToLower(strings.TrimSpace(line[:i]))] = strings.TrimSpace(line[i+1:])
			}
		}
		n := 0
		if v := headers["content-length"]; v != "" {
			n, _ = strconv.Atoi(v)
		}
		body := make([]byte, n)
		if n > 0 {
			if _, err := io.ReadFull(br, body); err != nil {
				return
			}
		}
		f.mu.Lock()
		f.methods = append(f.methods, method)
		f.bodies = append(f.bodies, string(body))
		f.mu.Unlock()
		if method == "SETUP" {
			fmt.Fprint(conn, "RTSP/1.0 200 OK\r\n"+
				"Transport: RTP/AVP/UDP;unicast;mode=record;server_port=6000;control_port=6001;timing_port=6002\r\n"+
				"Session: 1\r\nContent-Length: 0\r\n\r\n")
			continue
		}
		fmt.Fprint(conn, "RTSP/1.0 200 OK\r\nContent-Length: 0\r\n\r\n")
	}
}

func (f *fakeAirPlayRTSP) methodsSeen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.methods...)
}

func (f *fakeAirPlayRTSP) requestBody(method string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, m := range f.methods {
		if m == method && i < len(f.bodies) {
			return f.bodies[i]
		}
	}
	return ""
}

func TestAirPlayConnectPreservesPlaybackAndSendsInitialVolume(t *testing.T) {
	f := startFakeAirPlayRTSP(t)
	c := NewCast(nil)
	defer c.Close()
	c.SetInitialVolume(func() float64 { return 0.5 })
	c.SetLocalStatus(func() (bool, bool, time.Duration, time.Duration) {
		return true, true, 42 * time.Second, 180 * time.Second
	})
	playCalls := 0
	c.SetLocalPlay(func(context.Context, domain.SearchSong) error {
		playCalls++
		return nil
	})
	dev := airplay.Device{
		ID: "AA:BB:CC:DD:EE:FF", Name: "Test Speaker",
		Addresses: []net.IP{net.IPv4(127, 0, 0, 1)}, Port: 7000, RAOPPort: f.port(),
		EncryptionTypes: []int{0},
	}
	k := &knownDevice{identity: "airplay:test", protocol: "AirPlay", airplay: &dev}
	song := domain.SearchSong{SongSummary: domain.SongSummary{ID: "1", Title: "正在播放"}}
	if err := c.doConnectAirPlay(k, castCmd{song: &song}); err != nil {
		t.Fatalf("doConnectAirPlay: %v", err)
	}
	if playCalls != 0 {
		t.Fatalf("已有播放源时不应重新起播，playCalls=%d", playCalls)
	}
	snap := c.Snapshot()
	if snap.Volume != 0.5 {
		t.Fatalf("初始音量快照=%v，期望 0.5", snap.Volume)
	}
	if snap.Position != 42*time.Second {
		t.Fatalf("进度=%v，期望保留 42s", snap.Position)
	}
	seen := strings.Join(f.methodsSeen(), ",")
	if !strings.Contains(seen, "SET_PARAMETER") {
		t.Fatalf("初始音量未下发，methods=%s", seen)
	}
	if body := f.requestBody("SET_PARAMETER"); !strings.Contains(body, "volume: -6.02") {
		t.Fatalf("初始音量 body=%q，期望 volume: -6.02", body)
	}
}
