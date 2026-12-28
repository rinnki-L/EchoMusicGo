package player

// 音量归一化（LUFS / ITU-R BS.1770）：
//
// 移植自上游 echo-audio/src/shared/normalization.rs 的「按响度把曲目拉向基准
// LUFS」思路，但**不做离线整曲扫描**——本仓库的取址是边下边播（Range 分块），
// 离线扫全曲要二次解码整首、成倍放大网络与 CPU。因此这里用播放中旁路出来的
// PCM 实时测量积分响度（复用 analysis.go 的 loudMeter），在积累约 3 秒后算出
// 一次性归一增益并保持到本曲结束；不随每帧抖动重算，避免响度「呼吸」。
//
// 处理层放在分析旁路（tapDecoder）之后、用户音量增益（gainDecoder）之前：
// 归一化只对齐「曲目自身响度」，用户音量仍在其后独立生效；测量取归一化前的
// 信号，读数稳定。增益 >1（抬升安静曲目）时复用 EQ 的无记忆软限幅，避免削波。
//
// 诚实限制：只依据开头约 3 秒估整曲响度，对「前奏很轻、副歌很响」的曲目会有
// 偏差（真正的整曲 ReplayGain 需离线分析）；这一点在 09 手验清单标注。

import (
	"math"
	"sync"

	mygoaudio "github.com/egoist/mygo/audio"
)

const (
	// 归一化基准 LUFS 的默认与可调范围。
	defaultNormalizeTarget = -18.0
	minNormalizeTarget     = -30.0
	maxNormalizeTarget     = -6.0
	// 归一化最大增益（dB）的默认与上限（同时用于抬升与衰减的对称钳制）。
	defaultNormalizeMaxGain = 12.0
	maxNormalizeMaxGainCap  = 24.0
	// normSettleSeconds 是「积累多久才定增益」的秒数；期间直通。
	normSettleSeconds = 3
)

// NormalizationSettings 是音量归一化设置。零值表示关闭、走默认基准与上限。
type NormalizationSettings struct {
	Enabled    bool
	TargetLUFS float64 // 基准响度（LUFS），默认 -18
	MaxGainDB  float64 // 最大增益/衰减（dB），默认 12
}

// normalized 收敛到合法范围：基准钳到 [-30,-6]，最大增益钳到 [1,24]，零值
// 走默认。NaN 一律回默认。
func (s NormalizationSettings) normalized() NormalizationSettings {
	if math.IsNaN(s.TargetLUFS) || s.TargetLUFS == 0 {
		s.TargetLUFS = defaultNormalizeTarget
	}
	s.TargetLUFS = clampFloat(s.TargetLUFS, minNormalizeTarget, maxNormalizeTarget)
	if math.IsNaN(s.MaxGainDB) || s.MaxGainDB <= 0 {
		s.MaxGainDB = defaultNormalizeMaxGain
	}
	if s.MaxGainDB > maxNormalizeMaxGainCap {
		s.MaxGainDB = maxNormalizeMaxGainCap
	}
	return s
}

// clampFloat 收敛到 [lo,hi]。
func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// computeNormalizationGain 由实测 LUFS 求线性增益：把响度拉到 target。
// lufs<=-70（近静音/无效）时返回 1（不归一）。dB 差对称钳到 ±maxGainDB。
func computeNormalizationGain(lufs, target, maxGainDB float64) float64 {
	if math.IsNaN(lufs) || math.IsInf(lufs, 0) || lufs <= -70 {
		return 1
	}
	db := target - lufs
	if db > maxGainDB {
		db = maxGainDB
	}
	if db < -maxGainDB {
		db = -maxGainDB
	}
	return math.Pow(10, db/20)
}

// normDecoder 在解码出口实时测响度并施加归一增益。测量取施加前信号，
// 增益在积累 normSettleSeconds 后定一次并保持。实现 mygoaudio.Decoder。
type normDecoder struct {
	mygoaudio.Decoder

	mu       sync.Mutex
	settings NormalizationSettings
	meter    *loudMeter
	rate     int
	ch       int
	fed      int64   // 已喂入帧数（用于判断是否积累够；Read 返回的是交错样本数）
	gain     float64 // 当前施加的线性增益（1=直通）
	settled  bool
}

// newNormDecoder 用给定设置包装解码器。meter 按底层采样率与声道（≤2）建。
func newNormDecoder(d mygoaudio.Decoder, settings NormalizationSettings) *normDecoder {
	ch := min(d.Channels(), 2)
	if ch < 1 {
		ch = 1
	}
	rate := d.SampleRate()
	return &normDecoder{
		Decoder:  d,
		settings: settings.normalized(),
		meter:    newLoudMeter(rate, ch),
		rate:     rate,
		ch:       ch,
		gain:     1,
	}
}

func (n *normDecoder) Read(buf []float32) (int, error) {
	nr, err := n.Decoder.Read(buf)
	if nr <= 0 {
		return nr, err
	}
	n.mu.Lock()
	if !n.settings.Enabled {
		n.mu.Unlock()
		return nr, err
	}
	// 定增益后停止喂入响度计：长曲继续每帧累计既浪费 CPU，也让 fed 无限增长。
	if !n.settled {
		n.meter.feed(buf[:nr])
		// Read 返回的是交错样本数；按帧累计，否则立体声会在约一半时间提前定增益。
		frames := nr
		if n.ch > 0 {
			frames = nr / n.ch
		}
		n.fed += int64(frames)
		if n.rate > 0 && n.fed >= int64(normSettleSeconds)*int64(n.rate) {
			if lufs, ok := n.meter.integrated(); ok {
				n.gain = computeNormalizationGain(lufs, n.settings.TargetLUFS, n.settings.MaxGainDB)
				n.settled = true
			}
		}
	}
	g := n.gain
	n.mu.Unlock()
	if g != 1 {
		if g > 1 {
			for i := 0; i < nr; i++ {
				buf[i] = softLimit(float32(float64(buf[i]) * g))
			}
		} else {
			for i := 0; i < nr; i++ {
				buf[i] = float32(float64(buf[i]) * g)
			}
		}
	}
	return nr, err
}

// SetPosition 复位测量与增益（seek 后旧数据不该串到新位置）。
func (n *normDecoder) SetPosition(frame int64) error {
	n.mu.Lock()
	if n.rate > 0 {
		ch := min(n.Decoder.Channels(), 2)
		if ch < 1 {
			ch = 1
		}
		n.meter = newLoudMeter(n.rate, ch)
	}
	n.fed = 0
	n.gain = 1
	n.settled = false
	n.mu.Unlock()
	return n.Decoder.SetPosition(frame)
}

// setSettings 热更新设置（来自 UI）；改设置后重新开始测量与定增益。
func (n *normDecoder) setSettings(s NormalizationSettings) {
	s = s.normalized()
	n.mu.Lock()
	n.settings = s
	n.fed = 0
	n.gain = 1
	n.settled = false
	if n.rate > 0 {
		ch := min(n.Decoder.Channels(), 2)
		if ch < 1 {
			ch = 1
		}
		n.meter = newLoudMeter(n.rate, ch)
	}
	n.mu.Unlock()
}

// ---- Player 侧接口 ----

// SetNormalization 设置音量归一化。设置记忆在 Player 上，切歌时自动重应用；
// 变化立即作用于当前音源的归一化层。
func (p *Player) SetNormalization(s NormalizationSettings) {
	s = s.normalized()
	p.mu.Lock()
	p.norm = s
	nd := p.normd
	p.mu.Unlock()
	if nd != nil {
		nd.setSettings(s)
	}
}

// Normalization 返回当前归一化设置。
func (p *Player) Normalization() NormalizationSettings {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.norm
}
