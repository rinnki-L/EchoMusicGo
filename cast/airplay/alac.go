package airplay

// 纯 Go 的 ALAC 编码器：输出 Apple Lossless 的 uncompressed/escape 帧。
//
// 这不是「假编码」：帧结构、ALACSpecificConfig magic cookie 与 Apple 的
// alac-encoder / Apple Lossless 规范一致，接收端可正常解码，只是不做自适应
// FIR + Rice 压缩，码率约等于 PCM（44.1k/16/2 ≈ 1.45 Mbps）。压缩编码留待
// Phase 2；Phase 1 的局域网链路优先正确与可验证。
//
// 位布局（16-bit stereo CPE，对照 alac-encoder 0.3.0 encode_stereo_escape）：
//   3 bits element tag = CPE(1)
//   4 bits element instance = 0
//   12 bits reserved = 0
//   4 bits header = partial<<3 | 1（LSB=1 表示未压缩）
//   [32 bits sample count，仅 partial]
//   每帧 L,R 各 16 bits（two's complement）
//   3 bits END(7)，然后按字节对齐。

import (
	"encoding/binary"
	"errors"
)

const (
	// ALACFrameSize is the frames-per-packet used by AirPlay realtime audio.
	ALACFrameSize = 352
	// ALACSampleRate is the only output rate of the Phase 1 encoder.
	ALACSampleRate = 44100
)

// ALACEncoder encodes interleaved 16-bit PCM into ALAC frames.
type ALACEncoder struct {
	sampleRate int
	channels   int
	frameSize  int
}

// NewALACEncoder creates a 44.1 kHz 16-bit stereo encoder with 352-frame packets.
func NewALACEncoder() *ALACEncoder {
	return &ALACEncoder{sampleRate: ALACSampleRate, channels: 2, frameSize: ALACFrameSize}
}

// NewALACEncoderFor creates an encoder for tests / future codecs. Phase 1 only
// supports 16-bit PCM at 44.1 kHz and 1-2 channels.
func NewALACEncoderFor(sampleRate, channels, frameSize int) (*ALACEncoder, error) {
	if sampleRate != ALACSampleRate {
		return nil, errors.New("airplay: Phase1 ALAC 只支持 44100 Hz")
	}
	if channels < 1 || channels > 2 {
		return nil, errors.New("airplay: Phase1 ALAC 只支持 1/2 声道")
	}
	if frameSize <= 0 || frameSize > 4096 {
		return nil, errors.New("airplay: ALAC 帧长无效")
	}
	return &ALACEncoder{sampleRate: sampleRate, channels: channels, frameSize: frameSize}, nil
}

// FrameSize returns frames per packet.
func (e *ALACEncoder) FrameSize() int { return e.frameSize }

// Channels returns the channel count.
func (e *ALACEncoder) Channels() int { return e.channels }

// MagicCookie returns the 24-byte ALACSpecificConfig.
func (e *ALACEncoder) MagicCookie() []byte {
	c := make([]byte, 24)
	binary.BigEndian.PutUint32(c[0:4], uint32(e.frameSize))
	c[4] = 0  // compatible version
	c[5] = 16 // bit depth
	c[6] = 40 // pb
	c[7] = 10 // mb
	c[8] = 14 // kb
	c[9] = byte(e.channels)
	binary.BigEndian.PutUint16(c[10:12], 255) // max run
	// max frame bytes / average bitrate stay 0 (unknown/VBR)
	binary.BigEndian.PutUint32(c[20:24], uint32(e.sampleRate))
	return c
}

// MaxPacketSize returns an upper bound for one encoded frame.
func (e *ALACEncoder) MaxPacketSize() int {
	return e.frameSize*e.channels*2 + 16
}

// Encode encodes one frame. samples is interleaved int16 of length
// frames*channels; frames may be less than FrameSize for a final partial frame.
func (e *ALACEncoder) Encode(samples []int16) ([]byte, error) {
	if len(samples) == 0 || len(samples)%e.channels != 0 {
		return nil, errors.New("airplay: ALAC 输入不是完整帧")
	}
	frames := len(samples) / e.channels
	if frames > e.frameSize {
		return nil, errors.New("airplay: ALAC 输入超过帧长")
	}
	partial := frames != e.frameSize
	w := &bitWriter{buf: make([]byte, e.MaxPacketSize())}
	tag := uint32(0) // SCE
	if e.channels == 2 {
		tag = 1 // CPE
	}
	w.write(tag, 3)
	w.write(0, 4) // element instance
	w.write(0, 12)
	header := uint32(1) // escape / not compressed
	if partial {
		header |= 1 << 3
	}
	w.write(header, 4)
	if partial {
		w.write(uint32(frames), 32)
	}
	for i := 0; i < frames; i++ {
		for ch := 0; ch < e.channels; ch++ {
			w.write(uint32(uint16(samples[i*e.channels+ch])), 16)
		}
	}
	w.write(7, 3) // END
	w.align()
	return w.buf[:w.nbits/8], nil
}

type bitWriter struct {
	buf   []byte
	nbits int
}

func (w *bitWriter) write(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		pos := w.nbits >> 3
		if pos >= len(w.buf) {
			w.buf = append(w.buf, 0)
		}
		if (v>>uint(i))&1 != 0 {
			w.buf[pos] |= 1 << uint(7-(w.nbits&7))
		}
		w.nbits++
	}
}

func (w *bitWriter) align() {
	for w.nbits&7 != 0 {
		w.write(0, 1)
	}
}
