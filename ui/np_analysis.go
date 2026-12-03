package ui

// 分析页（Cloudy ui_analysis.go 的移植，AGPL-3.0）：封面/唱片 + 正在播放卡、
// 双声道频谱、频谱瀑布、响度（LUFS）、峰值与削波、BPM、调性、音源信息、
// 当前歌词。分析只在停在本页时开启（只在本页 SetAnalyzing），暂停时定格。

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/player"
)

// npAnalyzer 是分析页需要的播放器读法；*player.Player 天然满足。
type npAnalyzer interface {
	Playing() bool
	Position() time.Duration
	Duration() time.Duration
	Analysis() (player.Analysis, bool)
	AnalysisLows(dst []float32) (int, float64)
	AnalysisBandHz(b int) float32
	AnalysisLoudness() (float64, float64, bool)
	AnalysisPeak(seconds float64) float32
	AnalysisChroma() ([12]float32, float64)
	SourceFormat() (rate, bits int)
}

const (
	npAnPx      = 220 // 瀑布画布宽
	npLoudSlots = 300 // 响度环
	npLowsSlots = 420 // 低频环
	npFullPeak  = 0.999
)

// npAnalysisView 是分析页的缓动/历史状态（跨帧保留）。
type npAnalysisView struct {
	stepped time.Time

	l, r, pkL, pkR [player.AnBands]float32
	lvL, lvR       float32
	holdL, holdR   float32
	holdLAt        time.Time
	holdRAt        time.Time
	bal, wid       float32
	low, mid, high float32
	bright         float32
	corr           float32
	peakBand       int
	peakHz         float32
	live           bool
	liveAt         time.Time

	loud         [npLoudSlots]float32
	loudN, loudI int
	loudAt       time.Time

	readAt         time.Time
	lufsM, lufsS   float64
	lufsOK         bool
	peak, peakSong float32
	clips          int
	clipAt         time.Time
	key            string
	keySure        float32
	of             string
	paused         float32

	lows    [npLowsSlots]float32
	bpmHist []float32
	bpm     float32
	tempoAt time.Time
	beat    float32
	beatAt  time.Time
	flux    float32
	lastLow float32

	gram   [2]*ui.Canvas
	front  int
	gramAt time.Time
}

func npExpf(x float32) float32 { return float32(math.Exp(float64(x))) }
func npAbs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

// step 把分析状态推进到 now（每帧一次）。
func (v *npAnalysisView) step(now time.Time, pl npAnalyzer, songID string) {
	if now == v.stepped {
		return
	}
	dt := float32(now.Sub(v.stepped).Seconds())
	if v.stepped.IsZero() || dt > 0.25 {
		dt = 1.0 / 60
	}
	v.stepped = now
	playing := pl.Playing()
	pk := 1 - npExpf(-dt*8)
	if playing {
		v.paused -= v.paused * pk
	} else {
		v.paused += (1 - v.paused) * pk
	}
	v.beat = max(0, v.beat-dt*4)
	if songID != v.of {
		v.of = songID
		v.peakSong, v.clips, v.key, v.keySure = 0, 0, "", 0
		v.readAt = time.Time{}
	}
	if !playing {
		return // 暂停：定格
	}
	an, ok := pl.Analysis()
	if ok {
		v.live, v.liveAt = true, now
	} else if now.Sub(v.liveAt) > 400*time.Millisecond {
		v.live = false
	}
	up, down := 1-npExpf(-dt*24), 1-npExpf(-dt*7)
	ease := func(x *float32, to float32) {
		k := down
		if to > *x {
			k = up
		}
		*x += (to - *x) * k
	}
	var sumL, sumR, diff, wsum, top float32
	var low, mid, high float32
	topI := -1
	for i := 0; i < player.AnBands; i++ {
		var a, b float32
		if ok {
			a, b = an.L[i], an.R[i]
		}
		ease(&v.l[i], a)
		ease(&v.r[i], b)
		v.pkL[i] = max(v.l[i], v.pkL[i]-dt*0.35)
		v.pkR[i] = max(v.r[i], v.pkR[i]-dt*0.35)
		sumL += v.l[i]
		sumR += v.r[i]
		diff += npAbs32(v.l[i] - v.r[i])
		mono := (v.l[i] + v.r[i]) / 2
		if mono > top {
			top, topI = mono, i
		}
		wsum += mono * float32(i)
		switch {
		case i < 12:
			low += mono
		case i < 36:
			mid += mono
		default:
			high += mono
		}
	}
	level := func(rms float32) float32 {
		if rms <= 0 {
			return 0
		}
		return clamp01((20*float32(math.Log10(float64(rms))) + 54) / 60)
	}
	var tl, tr float32
	if ok {
		tl, tr = level(an.RmsL), level(an.RmsR)
	}
	ease(&v.lvL, tl)
	ease(&v.lvR, tr)
	hold := func(lv float32, h *float32, at *time.Time) {
		if lv >= *h {
			*h, *at = lv, now
		} else if now.Sub(*at) > 900*time.Millisecond {
			*h = max(lv, *h-dt*0.5)
		}
	}
	hold(v.lvL, &v.holdL, &v.holdLAt)
	hold(v.lvR, &v.holdR, &v.holdRAt)
	s := 1 - npExpf(-dt*6)
	tot := sumL + sumR
	bal, wid, bright := float32(0), float32(0), float32(0)
	if tot > 0.05 {
		bal = (sumR - sumL) / tot
		wid = clamp01(diff / tot * 2.5)
		bright = clamp01(wsum / (tot / 2) / 40)
	}
	v.bal += (bal - v.bal) * s
	v.wid += (wid - v.wid) * s
	v.bright += (bright - v.bright) * s
	v.low += (clamp01(low/12*1.25) - v.low) * s
	v.mid += (clamp01(mid/24*1.4) - v.mid) * s
	v.high += (clamp01(high/28*1.7) - v.high) * s
	corr := float32(0)
	if ok {
		corr = an.Corr
	}
	v.corr += (corr - v.corr) * s
	v.peakBand = -1
	if top > 0.04 {
		v.peakBand = topI
		v.peakHz = pl.AnalysisBandHz(topI)
	}
	if ok {
		rise := max(0, an.Low-v.lastLow)
		v.lastLow = an.Low
		v.flux += (rise - v.flux) * 0.05
		if rise > v.flux*1.8+0.03 && now.Sub(v.beatAt) > 220*time.Millisecond {
			v.beat, v.beatAt = 1, now
		}
	}
	if now.Sub(v.readAt) >= 200*time.Millisecond {
		v.readAt = now
		v.lufsM, v.lufsS, v.lufsOK = pl.AnalysisLoudness()
		v.peak = pl.AnalysisPeak(0.3)
		v.peakSong = max(v.peakSong, v.peak)
		if v.peak >= npFullPeak && now.Sub(v.clipAt) > 500*time.Millisecond {
			v.clips++
			v.clipAt = now
		}
		if ch, secs := pl.AnalysisChroma(); secs >= 8 {
			v.key, v.keySure = player.KeyOf(ch)
		}
	}
	if now.Sub(v.loudAt) >= 100*time.Millisecond {
		v.loudAt = now
		shown := (v.lvL + v.lvR) / 2
		if v.lufsOK {
			shown = npLufsShown(v.lufsS)
		}
		v.loud[v.loudI] = shown
		v.loudI = (v.loudI + 1) % len(v.loud)
		v.loudN = min(v.loudN+1, len(v.loud))
	}
	if now.Sub(v.tempoAt) >= time.Second {
		v.tempoAt = now
		n, per := pl.AnalysisLows(v.lows[:])
		if bpm, ok := player.TempoOf(v.lows[len(v.lows)-n:], per); ok {
			v.bpmHist = append(v.bpmHist, bpm)
			if len(v.bpmHist) > 7 {
				v.bpmHist = v.bpmHist[1:]
			}
			sorted := slices.Clone(v.bpmHist)
			slices.Sort(sorted)
			v.bpm = sorted[len(sorted)/2]
		} else if !v.live && now.Sub(v.liveAt) > 20*time.Second {
			v.bpmHist, v.bpm = v.bpmHist[:0], 0
		}
	}
}

// moving 报告分析页是否还需要续帧。
func (v *npAnalysisView) moving(playing bool) bool {
	return playing || v.beat > 0 || v.paused < 0.995
}

func npLufsShown(lufs float64) float32 { return clamp01(float32((lufs + 30) / 26)) }
