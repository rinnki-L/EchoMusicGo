package ui

// 均衡器设置页：10 段滑杆 + 预设 + 前级 + 开关 / 旁路，改动实时生效并落盘。
// 界面状态（EQState）与 player.EQSettings 字段一一对应，但独立定义，避免 ui
// 直接依赖 player 的内部类型；接线层（wiredeps.go）负责两者互转。

import (
	"log"
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
)

const (
	// EQBandCount 是均衡器频段数，必须与 player.EQBands 一致。
	EQBandCount = 10
	// EQ 增益与前级的界面可调范围（dB），与 player 的钳制范围一致。
	eqMinGainDB   = -12.0
	eqMaxGainDB   = 12.0
	eqMinPreampDB = -12.0
	eqMaxPreampDB = 12.0
)

// eqBandFreqs 是 10 段中心频率（Hz），与 player 的 eqFrequencies 一致。
var eqBandFreqs = [EQBandCount]float64{31, 62, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

// EQState 是均衡器的界面状态。
type EQState struct {
	Enabled bool
	Bypass  bool
	Preamp  float64
	Gains   [EQBandCount]float64
	Preset  string
}

// eqPreset 是一组固定的增益（key 落盘、label 显示）。
type eqPreset struct {
	key   string
	label string
	gains [EQBandCount]float64
}

// eqPresets 是内置预设。频段顺序 31…16k Hz，单位 dB。
var eqPresets = []eqPreset{
	{"flat", "平直", [EQBandCount]float64{0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	{"pop", "流行", [EQBandCount]float64{-1, 0, 1, 2, 2, 0, -1, 1, 2, 1}},
	{"rock", "摇滚", [EQBandCount]float64{3, 2, 1, -1, -2, 0, 1, 2, 3, 3}},
	{"classical", "古典", [EQBandCount]float64{2, 1, 0, 0, 0, 0, -1, -1, 1, 2}},
	{"vocal", "人声", [EQBandCount]float64{-2, -1, 0, 2, 3, 3, 2, 1, 0, -1}},
	{"electronic", "电子", [EQBandCount]float64{4, 3, 1, 0, -1, 0, 0, 1, 3, 4}},
	{"jazz", "爵士", [EQBandCount]float64{2, 1, 0, 1, -1, -1, 0, 0, 1, 2}},
}

// eqPresetCustom 是手动调整后的预设名（不对应任何内置预设）。
const eqPresetCustom = "custom"

func defaultEQState() EQState { return EQState{Preset: "flat"} }

// clampEQValue 收敛到 [lo, hi]；NaN 归 0。
func clampEQValue(v, lo, hi float64) float64 {
	switch {
	case v != v:
		return 0
	case v < lo:
		return lo
	case v > hi:
		return hi
	default:
		return v
	}
}

// normalized 把 EQState 收敛到合法范围。
func (s EQState) normalized() EQState {
	s.Preamp = clampEQValue(s.Preamp, eqMinPreampDB, eqMaxPreampDB)
	for i := range s.Gains {
		s.Gains[i] = clampEQValue(s.Gains[i], eqMinGainDB, eqMaxGainDB)
	}
	if s.Preset == "" {
		s.Preset = "flat"
	}
	return s
}

// eqPresetByKey 按 key 找预设。
func eqPresetByKey(key string) (eqPreset, bool) {
	for _, p := range eqPresets {
		if p.key == key {
			return p, true
		}
	}
	return eqPreset{}, false
}

// eqPresetLabel 返回预设的显示名；未知/自定义返回「自定义」。
func eqPresetLabel(key string) string {
	if p, ok := eqPresetByKey(key); ok {
		return p.label
	}
	return "自定义"
}

// eqBandLabel 返回频段标签，>=1k 用 kHz。
func eqBandLabel(b int) string {
	f := eqBandFreqs[b]
	if f >= 1000 {
		return strconv.Itoa(int(f/1000)) + " kHz"
	}
	return strconv.Itoa(int(f)) + " Hz"
}

// formatEQDB 把 dB 值格式化成带符号文本。
func formatEQDB(v float64) string {
	if math.Abs(v) < 0.05 {
		return "0 dB"
	}
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if v > 0 {
		s = "+" + s
	}
	return s + " dB"
}

// equalizerSection 是均衡器设置卡片：开关 / 旁路 / 预设 / 前级 / 10 段。
func (s *Shell) equalizerSection(c *ui.Context, k *settingsKit) {
	k.group(c, "均衡器", func() {
		k.row(c, "启用均衡器", "对当前播放音量做 10 段频响调节，改动实时生效", func() {
			if settingSwitch(c, &s.eq.Enabled).Changed() {
				s.applyEQ()
				s.saveEQ()
				s.refresh()
			}
		})
		k.row(c, "旁路", "临时跳过均衡、保留全部设置", func() {
			if settingSwitch(c, &s.eq.Bypass).Changed() {
				s.applyEQ()
				s.saveEQ()
				s.refresh()
			}
		})
		k.row(c, "预设", "", func() {
			var btn ui.Element
			btn = settingChoose(c, eqPresetLabel(s.eq.Preset), func() {
				bd := btn.Bounds()
				s.openEQPresetMenu(bd.X, bd.Y+bd.H+4)
			})
		})
		k.row(c, "前级增益", "整体音量补偿（dB）", func() {
			s.eqSliderRow(c, EQBandCount, &s.eq.Preamp, "前级增益", eqMinPreampDB, eqMaxPreampDB)
		})
		for b := 0; b < EQBandCount; b++ {
			idx := b
			k.row(c, eqBandLabel(idx), "", func() {
				s.eqSliderRow(c, idx, &s.eq.Gains[idx], eqBandLabel(idx), eqMinGainDB, eqMaxGainDB)
			})
		}
	})
}

// eqSliderRow 画一个 0.5 dB 步进的滑杆；拖动时实时应用，松手后落盘。
//
// 注意：MyGo 的 Slider 走 value input，Dragging() 恒为 false、拖动期间
// Changed() 每帧为真（见 scrub.go 的说明）。所以用 HandleInput 跟踪指针
// 按下/松开，只有松手后才落盘，避免拖动中每帧写盘。
func (s *Shell) eqSliderRow(c *ui.Context, idx int, dst *float64, label string, lo, hi float64) {
	v := *dst
	sl := ui.Slider(c, &v, lo, hi).Width(180).Label(label)
	held := &s.eqHeld[idx]
	sl.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			*held = true
		case ui.InputPointerUp:
			*held = false
		}
		return false
	})
	if sl.Changed() {
		*dst = clampEQValue(math.Round(v*2)/2, lo, hi)
		if idx < EQBandCount {
			s.eq.Preset = eqPresetCustom
		}
		s.eqDirty = true
		s.eqSlider = idx
		s.applyEQ()
	}
	if s.eqDirty && !*held && s.eqSlider == idx {
		s.eqSlider = -1
		s.saveEQ()
	}
	ui.Text(c, formatEQDB(*dst)).TextColor(c.Theme().TextMuted).FontSize(CaptionSize)
}

// openEQPresetMenu 打开预设菜单。
func (s *Shell) openEQPresetMenu(x, y float32) {
	items := make([]cloudyMenuItem, 0, len(eqPresets))
	for _, p := range eqPresets {
		p := p
		text := p.label
		if p.key == s.eq.Preset {
			text = "✓ " + text
		}
		items = append(items, cloudyMenuItem{Label: text, Do: func() { s.chooseEQPreset(p.key) }})
	}
	s.openCloudyMenu(x, y, items)
}

// chooseEQPreset 应用一个内置预设并落盘。
func (s *Shell) chooseEQPreset(key string) {
	p, ok := eqPresetByKey(key)
	if !ok {
		return
	}
	s.eq.Preset = p.key
	s.eq.Gains = p.gains
	s.applyEQ()
	s.saveEQ()
	s.refresh()
}

// applyEQ 把当前 EQState 实时应用到播放内核（deps.ApplyEQ 未接线时无效）。
func (s *Shell) applyEQ() {
	if s.deps.ApplyEQ != nil {
		s.deps.ApplyEQ(s.eq)
	}
}

// saveEQ 把当前 EQState 落盘（deps.SaveEQ 未接线时只提示）。
func (s *Shell) saveEQ() {
	s.eqDirty = false
	save := s.deps.SaveEQ
	if save == nil {
		s.notice = "均衡器设置只在本次运行生效"
		return
	}
	if err := save(s.eq); err != nil {
		log.Printf("ui: 保存均衡器设置失败: %v", err)
		s.notice = "保存均衡器设置失败：" + s.briefReason(err)
	}
}
