package airplay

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
)

type fakeRTSPOptions struct {
	requireAuth bool
	transport   string
}

type fakeRTSP struct {
	ln      net.Listener
	opts    fakeRTSPOptions
	mu      sync.Mutex
	methods []string
	body    string
}

func startFakeRTSP(t *testing.T, opts fakeRTSPOptions) *fakeRTSP {
	t.Helper()
	if opts.transport == "" {
		opts.transport = "RTP/AVP/UDP;unicast;mode=record;server_port=6000;control_port=6001;timing_port=6002"
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeRTSP{ln: ln, opts: opts}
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

func (f *fakeRTSP) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func (f *fakeRTSP) serve(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	for {
		method, _, headers, body, err := readFakeRTSPRequest(br)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.methods = append(f.methods, method)
		if len(body) > 0 {
			f.body = string(body)
		}
		f.mu.Unlock()
		if f.opts.requireAuth && headers["authorization"] == "" {
			f.write(conn, 401, map[string]string{
				"WWW-Authenticate": `Digest realm="raop", nonce="abc123"`,
			})
			continue
		}
		switch method {
		case "SETUP":
			f.write(conn, 200, map[string]string{"Transport": f.opts.transport, "Session": "1"})
		default:
			f.write(conn, 200, nil)
		}
	}
}

func (f *fakeRTSP) write(conn net.Conn, code int, headers map[string]string) {
	var b strings.Builder
	fmt.Fprintf(&b, "RTSP/1.0 %d OK\r\n", code)
	for k, v := range headers {
		fmt.Fprintf(&b, "%s: %s\r\n", k, v)
	}
	b.WriteString("\r\n")
	_, _ = io.WriteString(conn, b.String())
}

func (f *fakeRTSP) methodsSeen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.methods...)
}

func readFakeRTSPRequest(br *bufio.Reader) (method, uri string, headers map[string]string, body []byte, err error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return "", "", nil, nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	parts := strings.SplitN(line, " ", 3)
	if len(parts) < 2 {
		return "", "", nil, nil, fmt.Errorf("bad request line")
	}
	method, uri = parts[0], parts[1]
	headers = make(map[string]string)
	for {
		line, err = br.ReadString('\n')
		if err != nil {
			return "", "", nil, nil, err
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
	if n > 0 {
		body = make([]byte, n)
		if _, err := io.ReadFull(br, body); err != nil {
			return "", "", nil, nil, err
		}
	}
	return method, uri, headers, body, nil
}

func testAirPlayDevice(port int, et ...int) Device {
	return Device{
		ID:              "AA:BB:CC:DD:EE:FF",
		Name:            "Test Speaker",
		Addresses:       []net.IP{net.IPv4(127, 0, 0, 1)},
		Port:            7000,
		RAOPPort:        port,
		EncryptionTypes: et,
	}
}

func TestSessionOpenAndControl(t *testing.T) {
	f := startFakeRTSP(t, fakeRTSPOptions{})
	dev := testAirPlayDevice(f.port(), 0)
	s := NewSession(dev)
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Open(ctx); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if s.State() != StatePlaying {
		t.Fatalf("state=%s", s.State())
	}
	ports := s.Ports()
	if ports.ServerPort != 6000 || ports.ControlPort != 6001 || ports.TimingPort != 6002 {
		t.Fatalf("ports=%+v", ports)
	}
	want := []string{"OPTIONS", "ANNOUNCE", "SETUP", "RECORD"}
	got := f.methodsSeen()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("methods=%v want %v", got, want)
	}
	if err := s.SetVolume(ctx, 0.5); err != nil {
		t.Fatalf("SetVolume: %v", err)
	}
	if err := s.Pause(ctx); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	if s.State() != StatePaused {
		t.Fatalf("state=%s", s.State())
	}
	if err := s.Resume(ctx); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if s.State() != StatePlaying {
		t.Fatalf("state=%s", s.State())
	}
	if err := s.Teardown(ctx); err != nil {
		t.Fatalf("Teardown: %v", err)
	}
	if s.State() != StateClosed {
		t.Fatalf("state=%s", s.State())
	}
}

func TestSessionOpenWithDigestAuth(t *testing.T) {
	f := startFakeRTSP(t, fakeRTSPOptions{requireAuth: true})
	s := NewSession(testAirPlayDevice(f.port(), 0))
	s.SetPassword("secret")
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Open(ctx); err != nil {
		t.Fatalf("Open with auth: %v", err)
	}
	if s.State() != StatePlaying {
		t.Fatalf("state=%s", s.State())
	}
}

func TestSessionOpenPasswordRequired(t *testing.T) {
	f := startFakeRTSP(t, fakeRTSPOptions{requireAuth: true})
	s := NewSession(testAirPlayDevice(f.port(), 0))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Open(ctx); err != ErrPasswordRequired {
		t.Fatalf("err=%v want ErrPasswordRequired", err)
	}
}

func TestSessionRejectsUnsupported(t *testing.T) {
	s := NewSession(Device{ID: "AA:BB:CC:DD:EE:FF", Addresses: []net.IP{net.IPv4(127, 0, 0, 1)}, Port: 7000})
	if err := s.Open(context.Background()); err == nil {
		t.Fatal("AirPlay2-only device should be rejected")
	}
	fp := NewSession(Device{ID: "AA:BB:CC:DD:EE:FF", Addresses: []net.IP{net.IPv4(127, 0, 0, 1)}, RAOPPort: 5000, EncryptionTypes: []int{3}})
	if err := fp.Open(context.Background()); err != ErrFairPlay {
		t.Fatalf("err=%v want ErrFairPlay", err)
	}
}

func TestParseTransportHeaderNoPorts(t *testing.T) {
	if _, err := parseTransportHeader(""); err == nil {
		t.Fatal("empty transport should fail")
	}
}
