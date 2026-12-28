package player

// 脉冲响应（IR）卷积试听：
//
// 音效广场下载的 .irs / .wav 是「把一段脉冲响应与音频做卷积」的音效（耳机/
// 房间/歌手音效）。这里用纯 Go 在解码出口对 PCM 做**均匀分块重叠相加（OLA）
// 的频域卷积**：把 IR 切成每块 B=1024 个抽头的分区，每个分区在 2B 点 FFT 上
// 与对应输入块相乘后累加，再做 IFFT 与重叠相加。复杂度与 IR 长度近似线性，
// 长 IR 也不会退化成 O(N·M) 的时域直接卷积，可实时播放。
//
// 对齐验证由 impulse_test.go 用「直接时域卷积」做参照钉住（同一段信号 + 同一
// IR，逐块卷积结果须与 O(N·M) 朴素卷积在容差内一致）。
//
// 格式：只认 RIFF/WAVE 容器（PCM 8/16/24/32 位与 IEEE float 32/64），多声道
// 下混为单声道 IR；采样率须与音频一致，否则按音频采样率解释（IR 本来就是
// 相对波形，重采样到音频率超出本 track 范围，按原样当系数用）。VPF 是闭源
// 参数包，无法忠实解析——显式标不支持，绝不假装生效。超过 maxImpulseSeconds
// 的 IR 截断（避免异常文件吃内存），已注释说明。

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"sync"

	mygoaudio "github.com/egoist/mygo/audio"
)

const (
	// convBlock B 是分块卷积的块大小（抽头数）；FFT 长度取 2B。
	convBlock = 1024
	// maxImpulseSeconds 是接受的 IR 最长秒数；超出截断，防异常文件吃内存。
	maxImpulseSeconds = 5
	// maxImpulseSamples 是 IR 的硬上限（按 48kHz 估 5s）。
	maxImpulseSamples = 48000 * maxImpulseSeconds
)

// ImpulseResponse 是一段已解析的单声道脉冲响应。
type ImpulseResponse struct {
	Samples    []float32 // 单声道、-1..1
	SampleRate int
	Frames     int
}

// errImpulseFormat 是 IR 格式不支持的错误（不写文件内容/路径）。
var errImpulseFormat = fmt.Errorf("player: 脉冲响应格式不支持（仅支持 RIFF/WAVE）")

// ParseImpulseResponse 解析一段 RIFF/WAVE 脉冲响应为单声道。多声道取均值下混。
func ParseImpulseResponse(data []byte) (*ImpulseResponse, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, errImpulseFormat
	}
	var (
		fmtTag          uint16
		channels        uint16
		sampleRate      uint32
		bitsPerSample   uint16
		dataChunk       []byte
		sawFmt, sawData bool
	)
	off := 12
	for off+8 <= len(data) {
		id := string(data[off : off+4])
		sz := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		body := off + 8
		if body+sz > len(data) {
			sz = len(data) - body
		}
		switch id {
		case "fmt ":
			if sz >= 16 {
				fmtTag = binary.LittleEndian.Uint16(data[body : body+2])
				channels = binary.LittleEndian.Uint16(data[body+2 : body+4])
				sampleRate = binary.LittleEndian.Uint32(data[body+4 : body+8])
				bitsPerSample = binary.LittleEndian.Uint16(data[body+14 : body+16])
				// WAVE_FORMAT_EXTENSIBLE：有效格式在 SubFormat GUID 前 2 字节。
				if fmtTag == 0xFFFE && sz >= 40 {
					fmtTag = binary.LittleEndian.Uint16(data[body+24 : body+26])
				}
				sawFmt = true
			}
		case "data":
			dataChunk = data[body : body+sz]
			sawData = true
		}
		off = body + sz
		if sz%2 == 1 { // RIFF 块按偶数字节对齐
			off++
		}
	}
	if !sawFmt || !sawData || channels == 0 || sampleRate == 0 {
		return nil, errImpulseFormat
	}
	samples, err := decodeWAVSamples(fmtTag, int(channels), int(bitsPerSample), dataChunk)
	if err != nil {
		return nil, err
	}
	// 下混：多声道取均值。
	var mono []float32
	if channels == 1 {
		mono = samples
	} else {
		frames := len(samples) / int(channels)
		mono = make([]float32, frames)
		for f := 0; f < frames; f++ {
			var sum float32
			for c := 0; c < int(channels); c++ {
				sum += samples[f*int(channels)+c]
			}
			mono[f] = sum / float32(channels)
		}
	}
	if len(mono) > maxImpulseSamples {
		mono = mono[:maxImpulseSamples]
	}
	if len(mono) == 0 {
		return nil, errImpulseFormat
	}
	return &ImpulseResponse{Samples: mono, SampleRate: int(sampleRate), Frames: len(mono)}, nil
}

// decodeWAVSamples 把 data 块按格式解成 -1..1 的 float32（交错）。
func decodeWAVSamples(fmtTag uint16, channels, bits int, data []byte) ([]float32, error) {
	switch fmtTag {
	case 1: // PCM 整数
		switch bits {
		case 8:
			out := make([]float32, len(data))
			for i, b := range data {
				out[i] = (float32(b) - 128) / 128
			}
			return out, nil
		case 16:
			n := len(data) / 2
			out := make([]float32, n)
			for i := 0; i < n; i++ {
				v := int16(binary.LittleEndian.Uint16(data[i*2:]))
				out[i] = float32(v) / 32768
			}
			return out, nil
		case 24:
			n := len(data) / 3
			out := make([]float32, n)
			for i := 0; i < n; i++ {
				b := data[i*3:]
				v := int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
				if v&0x800000 != 0 {
					v |= ^0xFFFFFF // 符号扩展
				}
				out[i] = float32(v) / float32(1<<23)
			}
			return out, nil
		case 32:
			n := len(data) / 4
			out := make([]float32, n)
			for i := 0; i < n; i++ {
				v := int32(binary.LittleEndian.Uint32(data[i*4:]))
				out[i] = float32(float64(v) / float64(1<<31))
			}
			return out, nil
		}
	case 3: // IEEE float
		switch bits {
		case 32:
			n := len(data) / 4
			out := make([]float32, n)
			for i := 0; i < n; i++ {
				out[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
			}
			return out, nil
		case 64:
			n := len(data) / 8
			out := make([]float32, n)
			for i := 0; i < n; i++ {
				out[i] = float32(math.Float64frombits(binary.LittleEndian.Uint64(data[i*8:])))
			}
			return out, nil
		}
	}
	return nil, errImpulseFormat
}

// LoadImpulseResponseFile 读取并解析一个本地 IR 文件（.irs/.wav）。
func LoadImpulseResponseFile(path string) (*ImpulseResponse, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("player: 读取脉冲响应失败")
	}
	return ParseImpulseResponse(data)
}

// ifft 是原地逆 FFT（共轭 → 正变换 → 共轭 → 除以 n）。
func ifft(x []complex128) {
	n := len(x)
	for i := range x {
		x[i] = complex(real(x[i]), -imag(x[i]))
	}
	fft(x)
	inv := 1 / float64(n)
	for i := range x {
		x[i] = complex(real(x[i])*inv, -imag(x[i])*inv)
	}
}

// convolver 是单声道的均匀分块重叠相加卷积器。
type convolver struct {
	n     int            // FFT 长度 = 2*convBlock
	h     [][]complex128 // 每个 IR 分区的频域系数
	ring  [][]complex128 // 最近 P 个输入块的频谱（环形）
	head  int
	carry []float64 // 上一块的重叠尾巴（长度 n，只用前 convBlock）
	xbuf  []complex128
	ybuf  []complex128
}

// newConvolver 用给定 IR 建卷积器（IR 会被分成 convBlock 长的分区）。
func newConvolver(ir []float32) *convolver {
	n := 2 * convBlock
	parts := (len(ir) + convBlock - 1) / convBlock
	if parts < 1 {
		parts = 1
	}
	c := &convolver{
		n:     n,
		h:     make([][]complex128, parts),
		ring:  make([][]complex128, parts),
		carry: make([]float64, n),
		xbuf:  make([]complex128, n),
		ybuf:  make([]complex128, n),
	}
	for p := 0; p < parts; p++ {
		buf := make([]complex128, n)
		start := p * convBlock
		for k := 0; k < convBlock && start+k < len(ir); k++ {
			buf[k] = complex(float64(ir[start+k]), 0)
		}
		fft(buf)
		c.h[p] = buf
	}
	return c
}

// process 处理一个输入块 dry（长度 convBlock），返回等长输出块。mix 为 0..1，
// 干湿混合：out = dry*(1-mix) + wet*mix。调用方保证每声道各自一个 convolver。
func (c *convolver) process(dry []float32, mix float64) []float32 {
	for i := 0; i < c.n; i++ {
		if i < convBlock {
			c.xbuf[i] = complex(float64(dry[i]), 0)
		} else {
			c.xbuf[i] = 0
		}
	}
	fft(c.xbuf)
	// 存入环形缓冲（拷贝，因为后续会被覆盖）。
	slot := make([]complex128, c.n)
	copy(slot, c.xbuf)
	c.ring[c.head] = slot
	c.head = (c.head + 1) % len(c.ring)
	// 频域累加：Y = Σ_p H[p] * X_{m-p}。
	for i := range c.ybuf {
		c.ybuf[i] = 0
	}
	for p := 0; p < len(c.h); p++ {
		xp := c.ring[(c.head-1-p+len(c.ring)*2)%len(c.ring)]
		if xp == nil {
			continue
		}
		hp := c.h[p]
		for k := 0; k < c.n; k++ {
			c.ybuf[k] += hp[k] * xp[k]
		}
	}
	ifft(c.ybuf)
	out := make([]float32, convBlock)
	for i := 0; i < convBlock; i++ {
		wet := real(c.ybuf[i]) + c.carry[i]
		c.carry[i] = real(c.ybuf[convBlock+i])
		if i < len(dry) {
			out[i] = float32(float64(dry[i])*(1-mix) + wet*mix)
		}
	}
	return out
}

// convoyBlock 是纯单声道分块卷积（供测试与内部复用）：把整段 signal 与 ir
// 卷积，返回长度 len(signal)+len(ir)-1 的结果。它按 convBlock 分块推进，
// 尾部用零补齐并冲掉 carry。
func convoyBlock(signal, ir []float32) []float32 {
	cv := newConvolver(ir)
	total := len(signal) + len(ir) - 1
	out := make([]float32, 0, total)
	zero := make([]float32, convBlock)
	for pos := 0; pos < len(signal); pos += convBlock {
		block := make([]float32, convBlock)
		copy(block, signal[pos:min(pos+convBlock, len(signal))])
		out = append(out, cv.process(block, 1)...)
	}
	// 冲掉尾部（一次 carry 足够覆盖 IR 尾部，因为 IR<maxImpulseSamples 但可能
	// 跨多个 block：继续推进零块，直到 carry 全零或达到 IR 长度对应的块数）。
	extra := (len(ir) + convBlock - 1) / convBlock
	for i := 0; i < extra; i++ {
		out = append(out, cv.process(zero, 1)...)
	}
	if len(out) > total {
		out = out[:total]
	}
	return out
}

// ---- 解码器包装 ----

// impulseDecoder 在解码出口施加 IR 卷积（可开关、可调干湿比）。未启用时直通。
// 它在频域卷积里按 convBlock 帧缓冲，引入约 1 块（约 23ms@44.1k）延迟。
type impulseDecoder struct {
	mygoaudio.Decoder

	mu      sync.Mutex
	enabled bool
	mix     float64
	ir      *ImpulseResponse
	ch      int
	cvs     []*convolver

	inFrames []float32 // 已积累但不足一块的交错输入
	outFIFO  []float32 // 待输出的交错样本
	eof      bool
	// tailPadded 表示上游 EOF 后的最后一个不足块已补零处理；随后还要按
	// IR 分区数继续用零块冲出全部混响尾。flushRemaining 是剩余零块数。
	tailPadded     bool
	flushRemaining int
	// pendingErr 是上游的非 EOF 错误；FIFO 排空后原样返回，不伪装成 EOF。
	pendingErr error
	// inTotal 是上游实际交付的帧数；outTotal 是已追加到 FIFO 的交错样本数；
	// limit 是 EOF 后算出的精确输出长度 (inTotal+IR-1)*ch，-1 表示未知。
	inTotal  int64
	outTotal int64
	limit    int64
}

func newImpulseDecoder(d mygoaudio.Decoder, ir *ImpulseResponse, enabled bool, mix float64) *impulseDecoder {
	ch := min(d.Channels(), 2)
	if ch < 1 {
		ch = 1
	}
	id := &impulseDecoder{Decoder: d, mix: clamp01(mix), ch: ch, enabled: enabled && ir != nil, ir: ir}
	id.rebuild()
	return id
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// rebuild 按当前 IR 重建每声道卷积器（IR 变化或声道数确定时调用）。
func (id *impulseDecoder) rebuild() {
	id.cvs = nil
	if id.ir == nil || len(id.ir.Samples) == 0 {
		return
	}
	id.cvs = make([]*convolver, id.ch)
	for c := 0; c < id.ch; c++ {
		id.cvs[c] = newConvolver(id.ir.Samples)
	}
	id.inFrames = id.inFrames[:0]
	id.outFIFO = id.outFIFO[:0]
	id.eof = false
	id.tailPadded = false
	id.flushRemaining = 0
	id.pendingErr = nil
	id.inTotal = 0
	id.outTotal = 0
	id.limit = -1
}

// SetPosition 清空分块缓冲与卷积器状态后定位：seek 后不能把旧位置的
// 输入残片或混响尾巴带到新位置（与 eqDecoder/normDecoder 的复位语义一致）。
func (id *impulseDecoder) SetPosition(frame int64) error {
	id.mu.Lock()
	id.rebuild()
	id.mu.Unlock()
	return id.Decoder.SetPosition(frame)
}

func (id *impulseDecoder) Read(buf []float32) (int, error) {
	id.mu.Lock()
	defer id.mu.Unlock()
	if !id.enabled || id.cvs == nil {
		return id.Decoder.Read(buf)
	}
	// 输出 FIFO 不足就继续从上游抽取并分块卷积。
	for len(id.outFIFO) < len(buf) && !id.done() {
		if !id.fillBlocks() {
			break
		}
	}
	n := copy(buf, id.outFIFO)
	id.outFIFO = id.outFIFO[n:]
	if n == 0 && id.done() {
		if id.pendingErr != nil {
			return 0, id.pendingErr
		}
		return 0, io.EOF
	}
	return n, nil
}

func (id *impulseDecoder) done() bool {
	if id.limit >= 0 && id.outTotal >= id.limit {
		return true
	}
	return id.eof && id.tailPadded && len(id.inFrames) == 0 && id.flushRemaining == 0
}

// fillBlocks 从上游读入直到攒够一个 convBlock 帧，做一次分块卷积并把输出
// 追加到 FIFO，返回是否产出了新样本。上游 EOF 时用零补齐最后一块，并按
// IR 分区数继续推零块冲出全部混响尾；输出长度在 EOF 时按
// (实际输入帧数 + IR 长度 - 1) 精确截断。非 EOF 错误保存到 pendingErr，
// FIFO 排空后由 Read 返回。
func (id *impulseDecoder) fillBlocks() bool {
	if id.limit >= 0 && id.outTotal >= id.limit {
		return false
	}
	for len(id.inFrames) < convBlock*id.ch && !id.eof {
		tmp := make([]float32, (convBlock*id.ch)-len(id.inFrames))
		n, err := id.Decoder.Read(tmp)
		if n > 0 {
			id.inFrames = append(id.inFrames, tmp[:n]...)
			id.inTotal += int64(n / id.ch)
		}
		if err != nil {
			id.eof = true
			if err != io.EOF {
				id.pendingErr = err
			}
			break
		}
		if n == 0 {
			id.eof = true
			break
		}
	}
	if id.eof && id.limit < 0 {
		if id.pendingErr != nil && id.inTotal == 0 {
			// 上游一开始就报错：不生成 IR 长度的零尾巴，直接进入错误返回。
			id.limit = 0
		} else {
			limit := (id.inTotal + int64(len(id.ir.Samples)) - 1) * int64(id.ch)
			if limit < 0 {
				limit = 0
			}
			id.limit = limit
		}
	}

	blockLen := convBlock * id.ch
	var block []float32
	switch {
	case len(id.inFrames) >= blockLen:
		block = make([]float32, blockLen)
		copy(block, id.inFrames[:blockLen])
		id.inFrames = id.inFrames[blockLen:]
	case id.eof && !id.tailPadded:
		// 上游结束且不足一块：零补齐最后一块，并开始尾部冲零。
		block = make([]float32, blockLen)
		copy(block, id.inFrames)
		id.inFrames = id.inFrames[:0]
		id.tailPadded = true
		if len(id.cvs) > 0 && len(id.cvs[0].h) > 0 {
			id.flushRemaining = len(id.cvs[0].h)
		}
	case id.eof && id.tailPadded && id.flushRemaining > 0:
		// 继续推零块，让每个 IR 分区的重叠尾巴都进入输出。
		block = make([]float32, blockLen)
		id.flushRemaining--
	default:
		return false
	}
	// 每声道分别卷积。
	perCh := make([][]float32, id.ch)
	for c := 0; c < id.ch; c++ {
		dry := make([]float32, convBlock)
		for f := 0; f < convBlock; f++ {
			dry[f] = block[f*id.ch+c]
		}
		perCh[c] = id.cvs[c].process(dry, id.mix)
	}
	// 交错追加；EOF 后按精确长度截断，避免输出 trailing zeros。
	for f := 0; f < convBlock; f++ {
		for c := 0; c < id.ch; c++ {
			if id.limit >= 0 && id.outTotal >= id.limit {
				break
			}
			id.outFIFO = append(id.outFIFO, perCh[c][f])
			id.outTotal++
		}
	}
	return true
}

// setImpulse 热更新 IR / 开关 / 干湿比（来自 UI）。只有 IR 或启用状态真正
// 变化时才重建卷积器；单纯拖干湿比只更新 mix，避免重做整段 FFT 分区。
func (id *impulseDecoder) setImpulse(ir *ImpulseResponse, enabled bool, mix float64) {
	id.mu.Lock()
	defer id.mu.Unlock()
	nextEnabled := enabled && ir != nil
	if id.ir != ir || id.enabled != nextEnabled || (nextEnabled && id.cvs == nil) {
		id.ir = ir
		id.enabled = nextEnabled
		id.mix = clamp01(mix)
		id.rebuild()
		return
	}
	id.mix = clamp01(mix)
}

// ---- Player 侧接口 ----

// SetImpulse 设置当前 IR 与干湿比；ir=nil 或 enabled=false 时直通。
func (p *Player) SetImpulse(ir *ImpulseResponse, mix float64, enabled bool) {
	p.mu.Lock()
	p.impulse = ir
	p.impulseMix = clamp01(mix)
	p.impulseOn = enabled && ir != nil
	on := p.impulseOn
	m := p.impulseMix
	id := p.impd
	p.mu.Unlock()
	if id != nil {
		id.setImpulse(ir, on, m)
	}
}

// SetImpulseEnabled 开/关卷积（保留已加载的 IR）。
func (p *Player) SetImpulseEnabled(on bool) {
	p.mu.Lock()
	p.impulseOn = on && p.impulse != nil
	ir := p.impulse
	mix := p.impulseMix
	enabled := p.impulseOn
	id := p.impd
	p.mu.Unlock()
	if id != nil {
		id.setImpulse(ir, enabled, mix)
	}
}

// SetImpulseMix 只更新干湿比，不重新读取 IR 文件/重建卷积器（供试听滑杆
// 连续拖动使用）。未加载 IR 时只记忆设置。
func (p *Player) SetImpulseMix(mix float64) {
	p.mu.Lock()
	p.impulseMix = clamp01(mix)
	current := p.impulseMix
	ir := p.impulse
	on := p.impulseOn
	id := p.impd
	p.mu.Unlock()
	if id != nil {
		id.setImpulse(ir, on, current)
	}
}

// LoadImpulse 读取本地 IR 文件并应用（mix 0..1，enabled 由调用方决定）。
func (p *Player) LoadImpulse(path string, mix float64) error {
	ir, err := LoadImpulseResponseFile(path)
	if err != nil {
		return err
	}
	p.SetImpulse(ir, mix, true)
	return nil
}

// ImpulseEnabled 报告卷积是否生效。
func (p *Player) ImpulseEnabled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.impulseOn && p.impulse != nil
}
