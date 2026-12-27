package ui

// 音量归一化设置页：开关 + 基准 LUFS + 最大增益。改动实时应用并落盘。
// 与播放内核的 player.NormalizationSettings 字段一一对应，接线层互转；
// ui 不直接依赖 player 类型。

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
)

const (
	// 与 player 的归一化范围一致（见 player/normalize.go）。
	normMinTarget = -30.0
	normMaxTarget = -6.0
	normMinGainDB = 1.0
	normMaxGainDB = 24.0
)

func clampNormalizeTarget(v float64) float64 {
	if v != v { // NaN
		return -18
	}
	return math.Max(normMinTarget, math.Min(normMaxTarget, v))
}

func clampNormalizeGain(v float64) float64 {
	if v != v {
		return 12
	}
	return math.Max(normMinGainDB, math.Min(normMaxGainDB, v))
}

func formatLUFS(v float64) string {
	return strconv.FormatFloat(v, 'f', 0, 64) + " LUFS"
}

// normalizationSection 是「音量归一化」卡片。追加在设置页末尾，避免推动
// 既有区块改变测试点击坐标。
func (s *Shell) normalizationSection(c *ui.Context, k *settingsKit) {
	k.group(c, "音量归一化", func() {
		k.row(c, "启用音量归一化", "按响度把每首歌拉到同一基准音量（依据开头约 3 秒估算）", func() {
			if settingSwitch(c, &s.normEnabled).Changed() {
				s.applyNormalize()
				s.saveNormalize()
				s.refresh()
			}
		})
		if !s.normEnabled {
			return
		}
		k.row(c, "基准响度", "-18 LUFS 接近广播标准；越接近 0 越响", func() {
			v := s.normTarget
			sl := ui.Slider(c, &v, normMinTarget, normMaxTarget).Width(180).Label("基准 LUFS")
			if sl.Changed() {
				s.normTarget = clampNormalizeTarget(math.Round(v))
				s.applyNormalize()
				s.saveNormalize()
				s.refresh()
			}
			ui.Text(c, formatLUFS(s.normTarget)).TextColor(c.Theme().TextMuted).FontSize(CaptionSize)
		})
		k.row(c, "最大增益", "抬升安静曲目的上限（dB），过高会放大底噪", func() {
			v := s.normMaxGain
			sl := ui.Slider(c, &v, normMinGainDB, normMaxGainDB).Width(180).Label("最大增益（dB）")
			if sl.Changed() {
				s.normMaxGain = clampNormalizeGain(math.Round(v))
				s.applyNormalize()
				s.saveNormalize()
				s.refresh()
			}
			ui.Text(c, strconv.FormatFloat(s.normMaxGain, 'f', 0, 64)+" dB").
				TextColor(c.Theme().TextMuted).FontSize(CaptionSize)
		})
	})
}

// applyNormalize 把当前归一化设置应用到播放内核。
func (s *Shell) applyNormalize() {
	if s.deps.ApplyNormalize != nil {
		s.deps.ApplyNormalize(s.normEnabled, s.normTarget, s.normMaxGain)
	}
}

// saveNormalize 把归一化设置落盘（deps.SaveNormalize 未接线时跳过）。
func (s *Shell) saveNormalize() {
	if s.deps.SaveNormalize == nil {
		return
	}
	if err := s.deps.SaveNormalize(s.normEnabled, s.normTarget, s.normMaxGain); err != nil {
		s.notice = "保存音量归一化失败：" + s.briefReason(err)
	}
}
