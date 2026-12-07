package ui

// 分析页（Cloudy 1.4.2 ui_analysis.go 的移植，AGPL-3.0）：按 1280×1036 的
// 固定构图排版，再整幅缩放到窗口。上卡是封面/半出唱片 + 正在播放 + 控件 +
// 进度 + 小频谱；下卡是立体声频谱、频谱瀑布、响度曲线、速度/调性、四路电平、
// 三行十二项读数；两卡之下是当前歌词（窗口够高时）。分析只在本页开启，
// 暂停时定格并灰化。

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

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
	AnalysisIntegratedLoudness() (lufs, gain float64, ok bool)
	SourceFormat() (rate, bits int)
}

// 构图尺寸：anW 是 scale 1 的最小宽度，anWMost 是宽窗口下的上限，
// anH 是含歌词的高度，anTightH 是不含歌词的高度。
const (
	anW      = 1280
	anWMost  = 1560
	anH      = 1036
	anCover  = 396
	anInfoY  = 18
	anInfoH  = 360
	anCardY  = 421
	anCardH  = 420 // 三行读数
	anLyricY = 898
	anTextX  = 615
	anLX     = 43
	anTight  = 0.62
	anTightH = anCardY + anCardH + 16
)

// 半出唱片、封面与唱片的相对位置。
const (
	anSleeveX = 32
	anRecX    = 187
	anRecY    = 22
	anRecD    = 352
)

const (
	npAnPx      = 220 // 瀑布画布宽
	npLoudSlots = 300 // 响度环（10 次/秒 × 30 秒）
	npFullPeak  = 0.999
	anLabelPx   = 320 // 唱片标签画布边长
)

// anCols 返回构图宽 W 时：上卡文字宽、下卡右列起点、下卡左列宽。
func anCols(W float32) (textW, rc, lw float32) {
	rc = W - 361
	return W - anTextX - 56, rc, rc - 48 - anLX
}

// analysisScale 返回构图的缩放与高度：先按含歌词的整幅算，放不下就
// 退到不含歌词的紧凑构图（歌词页已有歌词），最小 0.4，最大 1.1。
func analysisScale(w, h, top float32) (s, tall float32) {
	fit := func(tall float32) float32 { return max(0.4, min(1.1, (w-72)/anW, (h-top-24)/tall)) }
	if s = fit(anH); s >= anTight {
		return s, anH
	}
	return fit(anTightH), anTightH
}

// anFloor 是字号/按钮相对构图的放大下限：窗口越小越要保证可读、可点。
func anFloor(s float32) float32 { return min(0.85, 1.4*s) }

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

	loud, loudLin [npLoudSlots]float32
	loudN, loudI  int
	loudAt        time.Time
	dr            float32

	readAt         time.Time
	lufsM, lufsS   float64
	lufsOK         bool
	peak, peakSong float32
	clips          int
	clipAt         time.Time
	songLUFS       float64
	songGain       float64
	songOK         bool
	key            string
	keySure        float32
	of             string
	paused         float32

	lows    [420]float32
	bpmHist []float32
	bpm     float32
	tempoAt time.Time
	beat    float32
	beatAt  time.Time
	flux    float32
	lastLow float32

	// 频谱瀑布的环形历史：每列 64 段电平，gramN 是已写列数（可超过一圈）。
	// 直接按列画，不用 ui.Canvas：画布嵌在元素 Draw 里在 GPU 下取不到纹理。
	gram     [npAnPx][player.AnBands]uint8
	gramN    int
	gramAt   time.Time
	gramCols int // 已推入的列数（测试用来确认瀑布真的在走）

	// 唱片：角度、转速（0 停 1 全速，启动/收转像唱盘）、上次推进时间。
	turn  float64
	spin  float32
	recAt time.Time

	// 音源 chips 缓存：键覆盖所有影响输出的输入（音源类型/采样率/位数/已测响度
	// 与均衡），相同时直接复用上一帧结果，避免每帧 fmt.Sprintf 重建。
	chipsKey   string
	chipsCache []string
	chipsMore  bool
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
		// 换歌：上一首的累计读数清掉；响度环像参考一样继续滚。
		v.of = songID
		v.peakSong, v.clips, v.key, v.keySure = 0, 0, "", 0
		v.songOK = false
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
	if now.Sub(v.gramAt) >= 28*time.Millisecond {
		v.gramAt = now
		col := &v.gram[v.gramN%npAnPx]
		for b := 0; b < player.AnBands; b++ {
			col[b] = uint8(clamp01((v.l[b]+v.r[b])/2) * 255)
		}
		v.gramN++
		v.gramCols++
	}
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
		v.songLUFS, v.songGain, v.songOK = pl.AnalysisIntegratedLoudness()
		if ch, secs := pl.AnalysisChroma(); secs >= 8 {
			v.key, v.keySure = player.KeyOf(ch)
		}
	}
	if now.Sub(v.loudAt) >= 100*time.Millisecond {
		v.loudAt = now
		rms := float32(0)
		if ok {
			rms = (an.RmsL + an.RmsR) / 2
		}
		shown := (v.lvL + v.lvR) / 2
		if v.lufsOK {
			shown = npLufsShown(v.lufsS)
		}
		v.loud[v.loudI], v.loudLin[v.loudI] = shown, rms
		v.loudI = (v.loudI + 1) % len(v.loud)
		v.loudN = min(v.loudN+1, len(v.loud))
		v.dr = dynamicRange(v.loudLin[:], v.loudI, v.loudN)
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

// moving 报告分析页是否还需要续帧（含暂停后唱片收转）。
func (v *npAnalysisView) moving(playing bool) bool {
	return playing || v.beat > 0 || v.paused < 0.995 || v.spin > 0.002
}

func npLufsShown(lufs float64) float32 { return clamp01(float32((lufs + 30) / 26)) }

// dynamicRange 是最近 10 秒（最多 100 个 100 ms 点）里最响比平均高多少 dB。
func dynamicRange(ring []float32, i, n int) float32 {
	k := min(n, 100)
	var peak, sum float32
	for j := 1; j <= k; j++ {
		x := ring[(i-j+len(ring))%len(ring)]
		peak = max(peak, x)
		sum += x
	}
	mean := sum / float32(max(k, 1))
	if k < 30 || mean < 0.003 {
		return 0
	}
	return 20 * float32(math.Log10(float64(peak/mean)))
}

// anTick 是频谱上标出的频率。
type anTick struct {
	hz   float64
	name string
}

var anTicks = []anTick{{50, "50"}, {100, "100"}, {200, "200"}, {500, "500"}, {1000, "1k"}, {2000, "2k"}, {5000, "5k"}, {10000, "10k"}}

// anPitch 是 hz 在频段轴上的位置（30 Hz 为 0，16 kHz 为 1，按音高均匀）。
func anPitch(hz float64) float32 {
	return float32(math.Log(hz/30) / math.Log(16000.0/30))
}

// anHint 是分析页某个区块的说明（悬停提示）。
type anHint struct{ name, hint string }

// 右列电平与读数的位置。
const (
	anMeterY   = 128
	anMeterGap = 26
	anReadY    = 236
	anReadGap  = 60
	anReadPeak = 2
)

var anMeterHints = []anHint{
	{"左", "左声道此刻的电平，竖线是刚才的峰值"},
	{"右", "右声道此刻的电平，竖线是刚才的峰值"},
	{"平衡", "左右哪边更响：圆点偏左是左声道更响，在中线上是一样响"},
	{"宽度", "立体声有多宽：0 是单声道，越大左右两边差得越多"},
}

var anReadX = [4]float32{0, 82, 165, 247}

var anReadHints = []anHint{
	{"短期响度", "最近 3 秒的响度，按 EBU R128 标准测量；流媒体上的歌大多在 -14 左右"},
	{"瞬时响度", "最近 0.4 秒的响度（LUFS），跟着每一拍起伏"},
	{"峰值 dB", "最近 0.3 秒里最大的采样值；0 是满幅，到了 0 就可能削波失真，旁边会亮红点"},
	{"削波", "这首歌到现在有几次达到满幅（0 dBFS），次数越多越可能听到失真"},
	{"低频", "约 100 Hz 以下（鼓、贝斯）的能量"},
	{"中频", "约 100 Hz 到 1 kHz（人声、大部分乐器）的能量"},
	{"高频", "约 1 kHz 以上（镲片、齿音、空气感）的能量"},
	{"亮度", "声音的重心偏高还是偏低，越大听起来越明亮"},
	{"动态 dB", "近 30 秒里响的地方和轻的地方差多少 dB，越大起伏越大，压缩得越狠越小"},
	{"相关", "左右声道有多像：1 是完全一样（单声道），0 是毫不相关，负数说明相位相反"},
	{"主频 Hz", "此刻最响的频率"},
	{"剩余", "这首歌还剩多久"},
}

// anReadings 返回十二项读数，未测得为 "--"。
func (s *Shell) anReadings() [12]string {
	v := &s.an
	var out [12]string
	for i := range out {
		out[i] = "--"
	}
	if v.lufsOK {
		out[0], out[1] = fmt.Sprintf("%.1f", v.lufsS), fmt.Sprintf("%.1f", v.lufsM)
	}
	if v.peak > 0 {
		out[2] = fmt.Sprintf("%.1f", min(0, 20*math.Log10(float64(v.peak))))
	}
	if v.live || v.peakSong > 0 {
		out[3] = fmt.Sprint(v.clips)
	}
	pct := func(x float32) string { return fmt.Sprint(int(x*100 + 0.5)) }
	out[4], out[5], out[6], out[7] = pct(v.low), pct(v.mid), pct(v.high), pct(v.bright)
	if v.dr > 0 {
		out[8] = fmt.Sprintf("%.1f", v.dr)
	}
	if v.live {
		out[9] = fmt.Sprintf("%.2f", v.corr)
	}
	if v.peakBand >= 0 && v.peakHz > 0 {
		if v.peakHz >= 1000 {
			out[10] = fmt.Sprintf("%.1fk", v.peakHz/1000)
		} else {
			out[10] = fmt.Sprint(int(v.peakHz + 0.5))
		}
	}
	if d := s.playerDuration(); d > 0 && s.player != nil {
		out[11] = "-" + formatClock(d-s.player.Position())
	}
	return out
}

// anSourceChips 是「正在播放」一行右侧的音源标签：格式、采样率、已测响度。
// 结果按输入做键缓存：音源类型/采样率/位数/响度/均衡不变时不再每帧重建。
func (s *Shell) anSourceChips(pl npAnalyzer) (chips []string, more bool) {
	kind := "在线音源"
	if src := s.playerSource(); src != "" {
		if ext := strings.TrimPrefix(filepath.Ext(strings.SplitN(src, "?", 2)[0]), "."); ext != "" {
			kind = strings.ToUpper(ext)
		}
	}
	rate, bits := pl.SourceFormat()
	v := &s.an
	key := kind + "|" + strconv.Itoa(rate) + "|" + strconv.Itoa(bits)
	if v.songOK {
		key += "|L" + strconv.FormatFloat(v.songLUFS, 'g', -1, 64) +
			"|G" + strconv.FormatFloat(v.songGain, 'g', -1, 64)
	} else {
		key += "|no"
	}
	if v.chipsKey == key {
		return v.chipsCache, v.chipsMore
	}
	chips = append(chips, kind)
	switch {
	case rate > 0 && bits > 0:
		chips = append(chips, fmt.Sprintf("%.1f kHz · %d bit", float64(rate)/1000, bits))
	case rate > 0:
		chips = append(chips, fmt.Sprintf("%.1f kHz", float64(rate)/1000))
	default:
		more = true
	}
	if v.songOK {
		t := fmt.Sprintf("已测 %.1f LUFS", v.songLUFS)
		if math.Abs(v.songGain) >= 0.05 {
			t += fmt.Sprintf(" · 均衡 %+.1f dB", v.songGain)
		}
		chips = append(chips, t)
	} else {
		more = true
	}
	v.chipsKey = key
	v.chipsCache = chips
	v.chipsMore = more
	return chips, more
}

// playerSource 返回当前播放源的 URL（没有则为空）；只用于取扩展名。
func (s *Shell) playerSource() string {
	if p, ok := s.player.(interface{ Source() player.Source }); ok {
		return p.Source().URL
	}
	return ""
}

// anBeatAlpha 是节拍圆点的亮度（随节拍衰减）。
func (v *npAnalysisView) beatAlpha() float32 { return 0.2 + 0.8*v.beat }
