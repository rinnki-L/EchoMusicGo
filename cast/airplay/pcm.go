package airplay

// PCM 源：把播放器解码出口的 float32 交错样本转成 44.1 kHz / 16-bit / stereo
// 的环形缓冲。采样率不同时用线性插值（够用且无依赖），单声道复制到双声道，
// 多于两声道只取前两路。缓冲满时丢弃最旧数据，保证投放延迟不会无限增长。

import (
	"math"
	"sync"
)

const (
	// pcmRingSeconds is the maximum buffered audio fed to the RTP sender.
	pcmRingSeconds = 4
)

// PCMSource is a thread-safe stereo 44.1 kHz/16-bit ring buffer. Write is
// called from the playback decode goroutine; ReadFrame from the RTP sender.
type PCMSource struct {
	mu     sync.Mutex
	ring   []int16 // interleaved stereo
	head   int     // index of oldest sample
	count  int     // number of stored samples (frames*2)
	conv   pcmConverter
	frames int
}

// NewPCMSource returns an empty source with a four-second ring.
func NewPCMSource() *PCMSource {
	frames := ALACSampleRate * pcmRingSeconds
	return &PCMSource{ring: make([]int16, frames*2), frames: frames}
}

// Write converts and appends interleaved float32 samples. It never blocks on
// the consumer; on overflow the oldest audio is dropped.
func (s *PCMSource) Write(samples []float32, channels, rate int) {
	if len(samples) == 0 || channels <= 0 || rate <= 0 {
		return
	}
	// 双轨交叠时两个解码 goroutine 会同时调用 Write；转换器状态与环形缓冲
	// 必须一起串行化。
	s.mu.Lock()
	defer s.mu.Unlock()
	converted := s.conv.convert(samples, channels, rate)
	if len(converted) == 0 {
		return
	}
	if len(converted) >= len(s.ring) {
		copy(s.ring, converted[len(converted)-len(s.ring):])
		s.head = 0
		s.count = len(s.ring)
		return
	}
	for i := 0; i < len(converted); i++ {
		idx := (s.head + s.count) % len(s.ring)
		s.ring[idx] = converted[i]
		if s.count < len(s.ring) {
			s.count++
		} else {
			s.head = (s.head + 1) % len(s.ring)
		}
	}
}

// ReadFrame copies up to len(dst) samples (interleaved stereo). It returns the
// number of samples copied; the caller pads any remainder with silence.
func (s *PCMSource) ReadFrame(dst []int16) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(dst)
	if n > s.count {
		n = s.count
	}
	for i := 0; i < n; i++ {
		dst[i] = s.ring[(s.head+i)%len(s.ring)]
	}
	s.head = (s.head + n) % len(s.ring)
	s.count -= n
	return n
}

// BufferedFrames reports how many stereo frames are queued.
func (s *PCMSource) BufferedFrames() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count / 2
}

// Clear drops all queued audio and resets the resampler.
func (s *PCMSource) Clear() {
	s.mu.Lock()
	s.head, s.count = 0, 0
	s.conv.reset()
	s.mu.Unlock()
}

type pcmConverter struct {
	inRate int
	pos    float64
	carryL float64
	carryR float64
	has    bool
}

func (c *pcmConverter) reset() {
	c.inRate = 0
	c.pos = 0
	c.carryL, c.carryR = 0, 0
	c.has = false
}

func (c *pcmConverter) convert(samples []float32, channels, rate int) []int16 {
	frames := len(samples) / channels
	if frames == 0 {
		return nil
	}
	if c.inRate != rate {
		c.reset()
		c.inRate = rate
	}
	if rate == ALACSampleRate {
		out := make([]int16, 0, frames*2)
		for i := 0; i < frames; i++ {
			l := float64(samples[i*channels])
			r := l
			if channels >= 2 {
				r = float64(samples[i*channels+1])
			}
			out = append(out, f32to16(l), f32to16(r))
		}
		return out
	}

	// Linear resampler with one-frame carry. `pos` is the source position
	// relative to the start of this callback's input; negative pos is valid
	// and interpolates from the previous callback's last frame.
	ratio := float64(rate) / ALACSampleRate
	out := make([]int16, 0, int(float64(frames)/ratio)+2)
	frame := func(i int) (float64, float64) {
		if i < 0 {
			return c.carryL, c.carryR
		}
		l := float64(samples[i*channels])
		r := l
		if channels >= 2 {
			r = float64(samples[i*channels+1])
		}
		return l, r
	}
	for c.pos < float64(frames-1) {
		i := int(math.Floor(c.pos))
		frac := c.pos - float64(i)
		l0, r0 := frame(i)
		l1, r1 := frame(i + 1)
		out = append(out, f32to16(l0+(l1-l0)*frac), f32to16(r0+(r1-r0)*frac))
		c.pos += ratio
	}
	c.carryL, c.carryR = frame(frames - 1)
	c.has = true
	c.pos -= float64(frames)
	return out
}

func f32to16(v float64) int16 {
	if v > 1 {
		v = 1
	} else if v < -1 {
		v = -1
	}
	return int16(math.Round(v * 32767))
}
