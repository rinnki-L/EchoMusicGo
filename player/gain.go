package player

// 音量增强（>100% 软件增益）：MyGo 的 SetVolume 是线性增益，超过 1 会直接
// 让输出越过数字满幅而削波。这里在解码器出口（分析旁路之后、交给 MyGo 播放
// 之前）再套一层 gainDecoder：仅当有效音量 >1 时对 PCM 乘增益，并复用 EQ 的
// 无记忆软限幅（softLimit）压住峰值，避免削波。
//
// 拆分方式（splitVolume）：有效音量 v 落在 [0, maxVolumeBoost]，
//   - v <= 1：原生音量 = v，软件增益 = 1（透明，零开销）；
//   - v >  1：原生音量 = 1，软件增益 = v（超出部分交给软限幅）。
// 这样 100% 以下完全走 MyGo 原生，行为与旧版一致；只有增强段才多一层处理。
//
// 线程模型：gain 由 UI 线程写、解码 goroutine 读，用 mu 串行化；分析旁路在
// tapDecoder 上、位于本层之前，因此分析读数不因音量增强而失真。

import (
	"io"
	"sync"

	mygoaudio "github.com/egoist/mygo/audio"
)

// maxVolumeBoost 是软件增益上限（150%），也是有效音量的钳制上界。与 UI 滑杆
// 上限一致（对齐上游 PlaybackVolumePanel.qml maximumVolume=150 的非投屏分支）。
const maxVolumeBoost = 1.5

// splitVolume 把有效音量拆成（原生音量, 软件增益）。见文件头说明。
func splitVolume(v float64) (native, gain float64) {
	if v <= 1 {
		if v < 0 {
			v = 0
		}
		return v, 1
	}
	if v > maxVolumeBoost {
		v = maxVolumeBoost
	}
	return 1, v
}

// gainDecoder 在解码出口按当前软件增益放大 PCM 并软限幅。增益 <=1 时完全
// 直通（不遍历缓冲）。实现 mygoaudio.Decoder，Close 关掉底层流。
type gainDecoder struct {
	mygoaudio.Decoder
	closeFn func() error

	mu   sync.Mutex
	gain float64
	mute bool
}

// newGainDecoder 包装一个解码器；初始增益 1（直通）。
func newGainDecoder(d mygoaudio.Decoder, closeFn func() error) *gainDecoder {
	return &gainDecoder{Decoder: d, closeFn: closeFn, gain: 1}
}

func (g *gainDecoder) Read(buf []float32) (int, error) {
	n, err := g.Decoder.Read(buf)
	if n > 0 {
		g.mu.Lock()
		gain, mute := g.gain, g.mute
		g.mu.Unlock()
		if mute {
			for i := 0; i < n; i++ {
				buf[i] = 0
			}
		} else if gain > 1 {
			for i := 0; i < n; i++ {
				buf[i] = softLimit(float32(float64(buf[i]) * gain))
			}
		}
	}
	return n, err
}

// setGain 更新软件增益（UI 线程）；<=0 视为静音直通（原生音量已处理静音）。
func (g *gainDecoder) setGain(gain float64) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.gain = gain
	g.mu.Unlock()
}

// setMute 让本解码层输出静音，但不影响上游 tap（AirPlay 投放时本机扬声器
// 静音，PCM 仍送给接收器）。
func (g *gainDecoder) setMute(mute bool) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.mute = mute
	g.mu.Unlock()
}

func (g *gainDecoder) Close() error {
	if g.closeFn != nil {
		return g.closeFn()
	}
	if c, ok := g.Decoder.(io.Closer); ok {
		return c.Close()
	}
	return nil
}
