package airplay

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

func TestRTSPRequestSerialize(t *testing.T) {
	req := newRTSPRequest("ANNOUNCE", "rtsp://192.168.1.2/123")
	req.header("Content-Type", "application/sdp")
	req.header("User-Agent", "AirPlay/745.83")
	req.body = []byte("v=0\r\n")
	data := string(req.serialize(7))
	if !strings.HasPrefix(data, "ANNOUNCE rtsp://192.168.1.2/123 RTSP/1.0\r\n") {
		t.Fatalf("request line: %q", data)
	}
	for _, want := range []string{"CSeq: 7\r\n", "Content-Length: 5\r\n", "Content-Type: application/sdp\r\n", "\r\nv=0\r\n"} {
		if !strings.Contains(data, want) {
			t.Fatalf("missing %q in\n%s", want, data)
		}
	}
	if !strings.HasSuffix(data, "v=0\r\n") {
		t.Fatalf("body tail: %q", data)
	}
}

func TestReadRTSPResponse(t *testing.T) {
	raw := "RTSP/1.0 200 OK\r\nCSeq: 3\r\nTransport: RTP/AVP/UDP;unicast;server_port=6000\r\nContent-Length: 5\r\n\r\nhello"
	resp, err := readRTSPResponse(bufio.NewReader(bytes.NewReader([]byte(raw))))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if resp.status != 200 || resp.text != "OK" || resp.header("cseq") != "3" {
		t.Fatalf("resp=%+v", resp)
	}
	if string(resp.body) != "hello" {
		t.Fatalf("body=%q", resp.body)
	}
	if _, err := readRTSPResponse(bufio.NewReader(strings.NewReader("BAD\r\n\r\n"))); err == nil {
		t.Fatal("bad status line should fail")
	}
	truncated := "RTSP/1.0 200 OK\r\nContent-Length: 10\r\n\r\nshort"
	if _, err := readRTSPResponse(bufio.NewReader(strings.NewReader(truncated))); err == nil {
		t.Fatal("truncated body should fail")
	}
}

func TestDigestAuthorizationRFC2617(t *testing.T) {
	www := `Digest realm="testrealm@host.com", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093"`
	auth := digestAuthorization("Mufasa", "Circle Of Life", "GET", "/dir/index.html", www)
	if !strings.Contains(auth, `username="Mufasa"`) || !strings.Contains(auth, `realm="testrealm@host.com"`) {
		t.Fatalf("auth=%s", auth)
	}
	// The RFC 2617 response value for this vector.
	if !strings.Contains(auth, `response="670fd8c2df070c60b045671b8b24ff02"`) {
		t.Fatalf("wrong digest response: %s", auth)
	}
	if digestAuthorization("u", "p", "GET", "/", "Basic realm=x") != "" {
		t.Fatal("non-digest challenge should return empty")
	}
}

func TestParseTransportHeader(t *testing.T) {
	p, err := parseTransportHeader("RTP/AVP/UDP;unicast;mode=record;server_port=6000;control_port=6001;timing_port=6002")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p.ServerPort != 6000 || p.ControlPort != 6001 || p.TimingPort != 6002 {
		t.Fatalf("ports=%+v", p)
	}
	if _, err := parseTransportHeader("RTP/AVP/UDP;unicast;mode=record"); err == nil {
		t.Fatal("missing server_port should fail")
	}
}
