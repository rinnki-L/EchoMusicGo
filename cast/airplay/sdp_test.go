package airplay

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestBuildSDPPlain(t *testing.T) {
	sdp := string(buildSDP(sdpConfig{
		StreamID: 123, LocalIP: "192.168.1.10", RemoteIP: "192.168.1.20",
		FrameSize: 352, BitDepth: 16, SampleRate: 44100, Channels: 2, LatencySamples: 22050,
	}))
	for _, want := range []string{
		"v=0\r\n",
		"o=iTunes 123 0 IN IP4 192.168.1.10\r\n",
		"c=IN IP4 192.168.1.20\r\n",
		"m=audio 0 RTP/AVP 96\r\n",
		"a=rtpmap:96 AppleLossless\r\n",
		"a=fmtp:96 352 0 16 40 10 14 2 255 0 0 44100\r\n",
		"a=min-latency:22050\r\n",
	} {
		if !strings.Contains(sdp, want) {
			t.Fatalf("missing %q in\n%s", want, sdp)
		}
	}
	if strings.Contains(sdp, "rsaaeskey") {
		t.Fatal("plain SDP should not carry keys")
	}
}

func TestBuildSDPEncrypted(t *testing.T) {
	key := make([]byte, 256)
	iv := make([]byte, 16)
	for i := range key {
		key[i] = byte(i)
	}
	for i := range iv {
		iv[i] = byte(0xA0 + i)
	}
	sdp := string(buildSDP(sdpConfig{
		StreamID: 1, LocalIP: "10.0.0.1", RemoteIP: "10.0.0.2",
		FrameSize: 352, BitDepth: 16, SampleRate: 44100, Channels: 2, LatencySamples: 22050,
		RSAKey: key, AESIV: iv,
	}))
	lines := strings.Split(sdp, "\r\n")
	var keyLine, ivLine string
	for _, l := range lines {
		if strings.HasPrefix(l, "a=rsaaeskey:") {
			keyLine = strings.TrimPrefix(l, "a=rsaaeskey:")
		}
		if strings.HasPrefix(l, "a=aesiv:") {
			ivLine = strings.TrimPrefix(l, "a=aesiv:")
		}
	}
	if keyLine == "" || ivLine == "" {
		t.Fatalf("missing encryption attrs:\n%s", sdp)
	}
	if strings.Contains(keyLine, "=") || strings.Contains(ivLine, "=") {
		t.Fatalf("base64 must be unpadded: %q %q", keyLine, ivLine)
	}
	if b, err := base64.RawStdEncoding.DecodeString(keyLine); err != nil || len(b) != 256 {
		t.Fatalf("key decode err=%v len=%d", err, len(b))
	}
	if b, err := base64.RawStdEncoding.DecodeString(ivLine); err != nil || len(b) != 16 {
		t.Fatalf("iv decode err=%v len=%d", err, len(b))
	}
}
