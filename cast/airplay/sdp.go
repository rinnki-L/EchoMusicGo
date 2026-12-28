package airplay

// RAOP ANNOUNCE 的 SDP。字段值对齐 airplay2-rs airplay-rtsp/src/sdp.rs：
// AppleLossless / 352 帧 / 16-bit / 40/10/14 / stereo / 255 / 0 / 0 / 44100，
// 可选 a=rsaaeskey 与 a=aesiv（Base64 无填充）。

import (
	"encoding/base64"
	"fmt"
	"strings"
)

type sdpConfig struct {
	StreamID       uint32
	LocalIP        string
	RemoteIP       string
	FrameSize      int
	BitDepth       int
	SampleRate     int
	Channels       int
	LatencySamples int
	RSAKey         []byte
	AESIV          []byte
}

func buildSDP(c sdpConfig) []byte {
	if c.FrameSize <= 0 {
		c.FrameSize = ALACFrameSize
	}
	if c.BitDepth <= 0 {
		c.BitDepth = 16
	}
	if c.SampleRate <= 0 {
		c.SampleRate = ALACSampleRate
	}
	if c.Channels <= 0 {
		c.Channels = 2
	}
	if c.LatencySamples <= 0 {
		c.LatencySamples = 22050
	}
	var b strings.Builder
	fmt.Fprintf(&b, "v=0\r\n")
	fmt.Fprintf(&b, "o=iTunes %d 0 IN IP4 %s\r\n", c.StreamID, c.LocalIP)
	fmt.Fprintf(&b, "s=iTunes\r\n")
	fmt.Fprintf(&b, "c=IN IP4 %s\r\n", c.RemoteIP)
	fmt.Fprintf(&b, "t=0 0\r\n")
	fmt.Fprintf(&b, "m=audio 0 RTP/AVP 96\r\n")
	fmt.Fprintf(&b, "a=rtpmap:96 AppleLossless\r\n")
	fmt.Fprintf(&b, "a=fmtp:96 %d 0 %d 40 10 14 %d 255 0 0 %d\r\n",
		c.FrameSize, c.BitDepth, c.Channels, c.SampleRate)
	if len(c.RSAKey) > 0 && len(c.AESIV) == 16 {
		b.WriteString("a=rsaaeskey:" + base64.RawStdEncoding.EncodeToString(c.RSAKey) + "\r\n")
		b.WriteString("a=aesiv:" + base64.RawStdEncoding.EncodeToString(c.AESIV) + "\r\n")
	}
	fmt.Fprintf(&b, "a=min-latency:%d\r\n", c.LatencySamples)
	return []byte(b.String())
}
