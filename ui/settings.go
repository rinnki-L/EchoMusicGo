package ui

// 设置页：默认音质 / 音量 / 外观 / 只读信息。外观按 Cloudy 的亮/暗/
// 跟随系统和强调色（8 色 + 桌面 + 封面 + 自定义取色盘），页面里不放假入口。
//
// 音质选择立即落盘（deps.SetQuality），下一次取址生效；音量复用播放栏的
// 链路（Slider 改动即 SetVolume，松手后 SaveVolume）。

import (
	"log"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"probe/internal/diag"
	"probe/internal/version"
)

// 音质取值对齐酷狗官方档位，必须与 store.Preferences.Quality /
// services.QualityFromPreference 一致。曲目缺某档时服务层自动降级。
var (
	qualityValues = []string{"standard", "higher", "flac", "high", "viper_tape", "viper_atmos"}
	qualityLabels = []string{"标准", "高品", "无损", "Hi-Res", "蝰蛇母带", "蝰蛇全景声"}
)

// normalizeQuality 收敛到支持的档位；空串、未知值都回退 standard。
func normalizeQuality(q string) string {
	switch strings.ToLower(strings.TrimSpace(q)) {
	case "higher":
		return "higher"
	case "flac":
		return "flac"
	case "high", "hires", "hi-res":
		return "high"
	case "viper_tape":
		return "viper_tape"
	case "viper_atmos":
		return "viper_atmos"
	default:
		return "standard"
	}
}

func qualityIndex(q string) int {
	q = normalizeQuality(q)
	for i, v := range qualityValues {
		if v == q {
			return i
		}
	}
	return 0
}

func qualityLabel(q string) string {
	i := qualityIndex(q)
	if i < 0 || i >= len(qualityLabels) {
		return qualityLabels[0]
	}
	return qualityLabels[i]
}

// chooseQuality 应用并保存默认音质；失败只提示，不改变已显示的选择。
func (s *Shell) chooseQuality(q string) {
	q = normalizeQuality(q)
	s.quality = q
	s.qualityPick = qualityIndex(q)
	set := s.deps.SetQuality
	if set == nil {
		s.notice = "未接入设置服务：音质选择只在本次运行生效"
		return
	}
	if err := set(q); err != nil {
		log.Printf("ui: 保存默认音质失败: %v", err)
		s.notice = "保存默认音质失败：" + s.briefReason(err) +
			"。本次运行仍按「" + qualityLabel(q) + "」取址"
		return
	}
	s.notice = "默认音质已设为「" + qualityLabel(q) + "」，下一次取址生效"
}

func (s *Shell) settingsPage(c *ui.Context) {
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		cloudyHeadingActions(c, s.tr("设置"), s.tr("音质、音量、歌词与外观"))
		pageScroll(c, 4, func() {
			k := s.settingsKit(c)
			// 外观 → 播放 → 歌词 → 窗口 → 关于，按 Cloudy 设置分类排列。
			s.appearanceSection(c, k)
			s.shortcutSection(c, k)
			k.group(c, "播放", func() {
				s.qualitySection(c, k)
				s.volumeSection(c, k)
				s.playbackBehaviorSection(c, k)
			})
			k.group(c, "歌词", func() {
				s.npSkinSection(c, k)
				s.lyricSkinSection(c, k)
				s.lyricSnapSection(c, k)
				s.lyricConvertSection(c, k)
				if s.deps.ToggleDesktopLyrics != nil {
					s.desktopLyricSection(c, k)
				}
			})
			if s.deps.LoadCloseToTray != nil || s.deps.SaveCloseToTray != nil {
				k.group(c, "窗口行为", func() {
					s.traySection(c, k)
				})
			}
			// 关于与诊断放在最后：既有测试的点击坐标依赖前面区块的位置，
			// 追加在末尾不会把托盘/窗口开关挤出可视区。
			s.privacySection(c, k)
			s.diagnosticsSection(c, k)
			s.updateSection(c, k)
			k.group(c, "关于", func() { s.aboutSection(c, k) })
			// 均衡器追加在页面末尾：既有测试的点击坐标/可视区依赖前面区块
			// 位置，新增大区块（10 段滑杆）追加在末尾不会把窗口开关挤出。
			s.equalizerSection(c, k)
			// t6b：听歌偏好与数据备份追加在最后，避免推动既有区块改变点击坐标。
			s.preferenceSection(c, k)
			s.backupSection(c, k)
			// 插件设置与插件管理入口追加在最末，避免移动既有区块。
			s.pluginSettingsSection(c, k)
			// 布局自定义（播放栏顺序 / 侧栏分组）追加在最末，避免移动既有
			// 区块改变测试点击坐标。
			s.layoutSection(c, k)
			// 开机自启（仅 Linux）也追加在最末。
			s.autostartSection(c, k)
			// 网络增强（DoH / 系统代理）追加在最末。
			s.networkSection(c, k)
			// 音量归一化追加在最末，避免推动既有区块改变点击坐标。
			s.normalizationSection(c, k)
			// 音频输出设备选择（pactl/wpctl）追加在最末。
			s.audioOutputSection(c, k)
			// W4：主题中心 / 自定义背景与语言切换追加在最末，避免推动
			// 既有设置项改变测试点击坐标。
			s.themeCenterSection(c, k)
			s.languageSection(c, k)
		})
	})
}

// appearanceSection 是 Cloudy「外观」：跟随系统 / 亮 / 暗 + 强调色。
// 切换立即生效并落盘（deps.LoadAppearance/SaveAppearance 存在时）。
func (s *Shell) appearanceSection(c *ui.Context, k *settingsKit) {
	k.group(c, "外观", func() {
		k.row(c, "主题", "", func() {
			if k.pick(c, "主题", &s.themePick, "跟随系统", "亮色", "暗色") {
				s.chooseTheme(s.themePick)
			}
		})
		k.rowWrap(c, "强调色", "", func() {
			for _, sw := range s.accentChoices(c) {
				selected := ui.Color{}
				if sw.value == s.accentHex || (sw.custom && accentIsCustom(s.accentHex)) {
					selected = c.Theme().Text
				}
				var box ui.Element
				if sw.custom {
					box = accentWheelSwatch(c, selected, sw.label)
				} else {
					box = accentSwatch(c, sw.color, selected, sw.label)
				}
				if box.Clicked() {
					if sw.custom {
						s.openAccentPicker(c)
					} else {
						s.chooseAccent(sw.value)
					}
				}
			}
		})
		k.row(c, "液态玻璃透明度", "", func() {
			v := float64(s.glassOpacity)
			sl := ui.Slider(c, &v, 0, 100).Width(180).Label("液态玻璃透明度")
			if sl.Changed() {
				s.setGlassOpacity(int(v + 0.5))
			}
			ui.Text(c, strconv.Itoa(s.glassOpacity)).TextColor(c.Theme().TextMuted).FontSize(CaptionSize)
		})
		k.row(c, "动效", "", func() {
			if k.pick(c, "动效", &s.motionLevel, "完整", "简洁", "关闭") {
				s.saveUiPrefs()
				s.refresh()
			}
		})
		k.row(c, "字体", "", func() {
			settingChoose(c, fontLabel(s.fontFamily), func() { s.openFontPicker() })
		})
	})
}

// cloudyAccents 是 Cloudy 的固定色板（ui_accent.go 的 accentColors），
// 空 hex 是应用默认的网易云红；其余按 Cloudy 的原值。
var cloudyAccents = []struct{ hex, label string }{
	{"", "网易云红"},
	{"#D97757", "陶土"},
	{"#E0A526", "琥珀"},
	{"#4E9E60", "青草"},
	{"#2E9191", "湖水"},
	{"#3D7BD9", "海蓝"},
	{"#7C5CD6", "紫罗兰"},
	{"#D6608E", "玫瑰"},
}

// accentChoice 是外观里的一颗色点。custom 打开取色盘，不落偏好。
type accentChoice struct {
	value, label string
	color        ui.Color
	custom       bool
}

// accentChoices 按 Cloudy 的顺序给出色板：我们的 8 色，再是桌面、
// 封面与自定义取色盘。
func (s *Shell) accentChoices(c *ui.Context) []accentChoice {
	def := paletteFor(c.Theme().Dark).accent
	out := make([]accentChoice, 0, len(cloudyAccents)+3)
	for _, a := range cloudyAccents {
		color := def
		if a.hex != "" {
			color = ui.Hex(a.hex)
		}
		out = append(out, accentChoice{value: a.hex, label: a.label, color: color})
	}
	sys := c.Preferences().Accent
	if sys.A == 0 {
		sys = ui.Hex("#8E8E93")
	}
	cover := ui.Hex("#8E8E93")
	if s.hasPlaying && s.covers != nil {
		if a, ok := s.covers.accent(s.nowPlaying.CoverURL); ok {
			cover = a
		}
	}
	return append(out,
		accentChoice{value: accentSystem, label: "桌面", color: sys},
		accentChoice{value: accentCover, label: "跟随封面", color: cover},
		accentChoice{value: "custom", label: "自定义", custom: true},
	)
}

// accentIsCustom 判断偏好是不是色板之外的自定义颜色。
func accentIsCustom(v string) bool {
	if parseAccent(v).A == 0 {
		return false
	}
	for _, a := range cloudyAccents {
		if a.hex != "" && strings.EqualFold(a.hex, v) {
			return false
		}
	}
	return true
}

// chooseTheme 立即生效并保存外观模式。
func (s *Shell) chooseTheme(mode int) {
	s.themeMode = mode
	s.themePick = mode
	s.saveAppearance()
}

// chooseAccent 立即生效并保存强调色。value 为 ""（网易云红）、
// accentCover、accentSystem 或 #RRGGBB。
func (s *Shell) chooseAccent(value string) {
	s.accentHex = normalizeAccentPref(value)
	s.saveAppearance()
	s.refresh()
}

// currentAccent 返回当前实际使用的强调色，供取色盘打开时起步。
func (s *Shell) currentAccent(c *ui.Context) ui.Color {
	switch s.accentHex {
	case accentSystem:
		if a := c.Preferences().Accent; a.A != 0 {
			return a
		}
	case accentCover:
		if s.hasPlaying && s.covers != nil {
			if a, ok := s.covers.accent(s.nowPlaying.CoverURL); ok {
				return a
			}
		}
	}
	if a := parseAccent(s.accentHex); a.A != 0 {
		return a
	}
	return c.Theme().Accent
}

// openAccentPicker 打开 Cloudy 的自定义主题色取色盘。
func (s *Shell) openAccentPicker(c *ui.Context) {
	s.accentDraft = s.currentAccent(c)
	s.accentOpen = true
	s.accentDirty = false
	s.refresh()
}

// closeAccentPicker 关闭取色盘；取色期间只预览，关闭时落盘一次。
func (s *Shell) closeAccentPicker() {
	if !s.accentOpen {
		return
	}
	s.accentOpen = false
	if s.accentDirty {
		s.accentDirty = false
		s.saveAppearance()
	}
	s.refresh()
}

// accentPicker 是自定义主题色的取色对话框，仿 Cloudy accentDialog：
// 取色即时预览，完成后保存。
func (s *Shell) accentPicker(c *ui.Context) {
	if !s.accentOpen {
		return
	}
	w, h := c.Size()
	ink := s.inkOn(false)
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.32)).OnClick(func() { s.closeAccentPicker() })
		pw, ph := min(float32(360), w-48), min(float32(520), h-80)
		panel := ui.Column(c).Absolute().Left((w - pw) / 2).Top((h - ph) / 2).
			Width(pw).Height(ph).Padding(20).Gap(12)
		s.dialogPane(panel, DialogRadius, false).Children(func() {
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, "自定义主题色").FontSize(20).FontWeight(700).Grow(1)
				if iconButton(c, iconClose, "关闭主题色选择", "关闭").Clicked() {
					s.closeAccentPicker()
				}
			})
			picker := ui.ColorPicker(c, &s.accentDraft)
			if picker.Changed() {
				s.accentDraft.A = 255
				s.accentHex = hexOf(s.accentDraft)
				s.accentDirty = true
				s.refresh()
			}
			ui.Text(c, "浅色和深色各自取合适的深浅，不会照搬这个颜色。").
				FontSize(11.5).TextColor(ink.muted).LineHeight(1.4)
			ui.Row(c).Justify(ui.End).Children(func() {
				if primaryButton(c, "完成").Clicked() {
					s.closeAccentPicker()
				}
			})
		})
	})
}

// saveUiPrefs 保存「液态玻璃 / 动效 / 字体 / 歌单排序」这组界面偏好。
// setGlassOpacity 应用并保存液态玻璃透明度；0 同时表示关闭玻璃。
func (s *Shell) setGlassOpacity(v int) {
	v = clampGlassOpacity(v)
	if v == s.glassOpacity && s.glassOff == (v == 0) {
		return
	}
	s.glassOpacity = v
	s.glassOff = v == 0
	save := s.deps.SaveGlassOpacity
	if save != nil {
		if err := save(v); err != nil {
			log.Printf("ui: 保存液态玻璃透明度失败: %v", err)
			s.notice = "保存液态玻璃透明度失败：" + s.briefReason(err)
		}
	}
	s.refresh()
}

func (s *Shell) saveUiPrefs() {
	save := s.deps.SaveUiPrefs
	if save == nil {
		s.notice = "界面设置只在本次运行生效"
		return
	}
	if err := save(s.glassOff, s.motionLevel, s.fontFamily, s.detailSort); err != nil {
		log.Printf("ui: 保存界面偏好失败: %v", err)
		s.notice = "保存界面设置失败：" + s.briefReason(err)
	}
}

func (s *Shell) saveAppearance() {
	save := s.deps.SaveAppearance
	if save == nil {
		s.notice = "外观设置只在本次运行生效"
		return
	}
	if err := save(themeModeString(s.themeMode), s.accentHex); err != nil {
		log.Printf("ui: 保存外观偏好失败: %v", err)
		s.notice = "保存外观设置失败：" + s.briefReason(err)
	}
}

// npSkinSection 是播放页皮肤：决定「歌词」页签的整体排版，选中即保存。
// 皮肤选项较多，分段控件会挤掉左侧标题列（实测标题被压成竖排、行高翻倍），
// 与「默认音质」一样改用下拉。
func (s *Shell) npSkinSection(c *ui.Context, k *settingsKit) {
	k.row(c, "播放页皮肤", "决定播放页歌词页签的整体排版；时计、镜台为高负载样式，小窗或减弱动效时自动降级", func() {
		var btn ui.Element
		btn = settingChoose(c, s.tr(npSkinLabel(s.npSkin)), func() {
			bd := btn.Bounds()
			s.openNpSkinMenu(bd.X, bd.Y+bd.H+4)
		})
	})
}

// openNpSkinMenu 打开播放页皮肤选择菜单。
func (s *Shell) openNpSkinMenu(x, y float32) {
	items := make([]cloudyMenuItem, 0, len(npSkins))
	for i, def := range npSkins {
		idx, label := i, s.tr(def.label)
		if i == s.npSkinPick {
			label = "✓ " + label
		}
		items = append(items, cloudyMenuItem{Label: label, Do: func() {
			s.chooseNpSkin(npSkins[idx].key)
		}})
	}
	s.openCloudyMenu(x, y, items)
}

// lyricSkinSection 是歌词皮肤：只改歌词高亮与桌面歌词配色，选中即保存。
func (s *Shell) lyricSkinSection(c *ui.Context, k *settingsKit) {
	k.row(c, "歌词皮肤", "", func() {
		if k.pick(c, "歌词皮肤", &s.lyricSkinPick, lyricSkinLabels()...) {
			s.chooseLyricSkin(lyricSkinAt(s.lyricSkinPick).key)
		}
	})
}

// chooseLyricSkin 立即应用并保存歌词皮肤。
func (s *Shell) chooseLyricSkin(key string) {
	key = normalizeLyricSkin(key)
	s.lyricSkin = key
	s.lyricSkinPick = lyricSkinIndex(key)
	save := s.deps.SaveLyricSkin
	if save == nil {
		s.notice = "歌词皮肤只在本次运行生效"
		s.refresh()
		return
	}
	if err := save(key); err != nil {
		log.Printf("ui: 保存歌词皮肤失败: %v", err)
		s.notice = "保存歌词皮肤失败：" + s.briefReason(err)
	}
	// 设置页与桌面歌词浮窗同处一个 Shell：立即刷新，歌词颜色马上跟着变。
	s.refresh()
}

// lyricSnapSection 是「进度条歌词吸附」开关：拖动进度条时对齐最近一句句首。
func (s *Shell) lyricSnapSection(c *ui.Context, k *settingsKit) {
	k.row(c, "进度条歌词吸附", "拖动进度条时对齐最近一句歌词句首", func() {
		if settingSwitch(c, &s.lyricSnap).Changed() {
			s.saveLyricSnap(s.lyricSnap)
		}
	})
}

// saveLyricSnap 保存歌词吸附开关；失败只提示，不改已显示状态。
func (s *Shell) saveLyricSnap(on bool) {
	if save := s.deps.SaveLyricSnap; save != nil {
		if err := save(on); err != nil {
			log.Printf("ui: 保存歌词吸附设置失败: %v", err)
			s.notice = "保存歌词吸附设置失败：" + s.briefReason(err)
		}
	}
	s.refresh()
}

// desktopLyricSection 是桌面歌词：字号、锁定与窗口尺寸，调整后立即生效并落盘。
func (s *Shell) desktopLyricSection(c *ui.Context, k *settingsKit) {
	k.row(c, "桌面歌词字号", "", func() {
		v := float64(s.desktopLyricSize)
		sl := ui.Slider(c, &v, 16, 72).Width(180).Label("桌面歌词字号")
		if sl.Changed() {
			size := int(v + 0.5)
			if size != s.desktopLyricSize {
				s.desktopLyricSize = size
				if s.deps.SaveDesktopLyricSize != nil {
					if err := s.deps.SaveDesktopLyricSize(size); err != nil {
						log.Printf("ui: 保存桌面歌词字号失败: %v", err)
					}
				}
				s.refresh()
			}
		}
		ui.Text(c, strconv.Itoa(s.desktopLyricSize)).TextColor(c.Theme().TextMuted).FontSize(CaptionSize)
	})
	if s.deps.SetDesktopLyricLock != nil {
		k.row(c, "锁定桌面歌词", "", func() {
			if settingSwitch(c, &s.desktopLyricLocked).Changed() {
				s.setDesktopLyricLocked(s.desktopLyricLocked)
			}
		})
	}
	k.row(c, "桌面歌词窗口", "", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, desktopLyricSizeLabel(s.desktopLyricWidth, s.desktopLyricHeight)).
				FontSize(14).TextColor(c.Theme().TextMuted).SingleLine()
			if pillButton(c, nil, "重置", c.Theme().SurfaceHover, c.Theme().Text).Clicked() {
				s.resetDesktopLyricWindow()
			}
		})
	})
}

func (s *Shell) qualitySection(c *ui.Context, k *settingsKit) {
	k.row(c, "默认音质", "", func() {
		// 档位较多（酷狗官方 6 档），用下拉而不是分段控件，避免挤爆行宽。
		var btn ui.Element
		btn = settingChoose(c, qualityLabel(s.quality), func() {
			bd := btn.Bounds()
			s.openQualityMenu(bd.X, bd.Y+bd.H+4)
		})
	})
}

// openQualityMenu 打开音质档位菜单。
func (s *Shell) openQualityMenu(x, y float32) {
	items := make([]cloudyMenuItem, 0, len(qualityValues))
	for i, label := range qualityLabels {
		idx, text := i, label
		if i == s.qualityPick {
			text = "✓ " + label
		}
		items = append(items, cloudyMenuItem{Label: text, Do: func() {
			if idx >= 0 && idx < len(qualityValues) {
				s.chooseQuality(qualityValues[idx])
			}
		}})
	}
	s.openCloudyMenu(x, y, items)
}

// playbackBehaviorSection 是「启动恢复上次播放 / 切歌淡入淡出」两个开关，
// 以及淡变的时长与曲线选择（仅开启淡变时显示）。
func (s *Shell) playbackBehaviorSection(c *ui.Context, k *settingsKit) {
	k.row(c, "启动恢复上次播放", "", func() {
		if settingSwitch(c, &s.playbackResume).Changed() {
			s.savePlaybackBehavior()
			s.refresh()
		}
	})
	k.row(c, "切歌淡入淡出", "", func() {
		if settingSwitch(c, &s.playbackFade).Changed() {
			s.applyCrossfade()
			s.savePlaybackBehavior()
			s.saveCrossfade()
			s.refresh()
		}
	})
	if !s.playbackFade {
		return
	}
	k.row(c, "淡变时长", "换曲淡入的时长（等功率曲线更平滑）", func() {
		sec := float64(s.fadeDurMS) / 1000
		sl := ui.Slider(c, &sec, 0, 12).Width(180).Label("淡变时长（秒）")
		if sl.Changed() {
			s.fadeDurMS = int(math.Round(sec*2) * 500) // 0.5 s 步进
			s.applyCrossfade()
			s.saveCrossfade()
			s.refresh()
		}
		ui.Text(c, formatFadeDuration(s.fadeDurMS)).TextColor(c.Theme().TextMuted).FontSize(CaptionSize)
	})
	k.row(c, "淡变曲线", "", func() {
		if k.pick(c, "淡变曲线", &s.fadeCurveIdx, "等功率", "线性") {
			s.applyCrossfade()
			s.saveCrossfade()
			s.refresh()
		}
	})
}

// fadeCurveName 把曲线下标转成落盘字符串（0 等功率 / 1 线性）。
func fadeCurveName(idx int) string {
	if idx == 1 {
		return "linear"
	}
	return "equalPower"
}

// fadeCurveIndex 把落盘字符串转回下标（未知/空串按等功率）。
func fadeCurveIndex(name string) int {
	if name == "linear" {
		return 1
	}
	return 0
}

// formatFadeDuration 把毫秒格式化成「2.0 s」。
func formatFadeDuration(ms int) string {
	if ms <= 0 {
		return "0 s"
	}
	return strconv.FormatFloat(float64(ms)/1000, 'f', 1, 64) + " s"
}

// applyCrossfade 把当前淡变（开关+时长+曲线）应用到播放内核。
func (s *Shell) applyCrossfade() {
	if s.deps.SetCrossfade != nil {
		s.deps.SetCrossfade(s.playbackFade, s.fadeDurMS, fadeCurveName(s.fadeCurveIdx))
		return
	}
	if s.deps.SetPlaybackFade != nil {
		s.deps.SetPlaybackFade(s.playbackFade)
	}
}

// saveCrossfade 把淡变时长/曲线落盘（deps.SaveCrossfade 未接线时不报错，仅跳过）。
func (s *Shell) saveCrossfade() {
	if s.deps.SaveCrossfade == nil {
		return
	}
	if err := s.deps.SaveCrossfade(s.fadeDurMS, fadeCurveName(s.fadeCurveIdx)); err != nil {
		log.Printf("ui: 保存淡变设置失败: %v", err)
		s.notice = "保存淡变设置失败：" + s.briefReason(err)
	}
}

func (s *Shell) savePlaybackBehavior() {
	save := s.deps.SavePlaybackBehavior
	if save == nil {
		return
	}
	if err := save(s.playbackResume, s.playbackFade); err != nil {
		log.Printf("ui: 保存播放行为失败: %v", err)
		s.notice = "保存播放行为失败：" + s.briefReason(err)
	}
}

func (s *Shell) volumeSection(c *ui.Context, k *settingsKit) {
	k.row(c, "音量", "", func() {
		vol := ui.Slider(c, &s.volume, 0, volumeMax).Width(180).Label("音量")
		if vol.Changed() {
			s.volume = clampUnit(s.volume)
			if s.player != nil {
				s.player.SetVolume(s.volume)
			}
			s.volumeDirty = true
		}
		if s.volumeDirty && !vol.Dragging() {
			s.saveVolume()
		}
		pct := percentText(s.volume)
		if s.volume > 1 {
			pct += " · 软件增益"
		}
		ui.Text(c, pct).TextColor(c.Theme().TextMuted).FontSize(CaptionSize)
	})
}

// layoutSection 是「布局」设置：播放栏右侧控件顺序/显隐 + 侧栏分组顺序/折叠。
// 基础可用版（上移/下移/隐藏），对齐上游 PlayerLayoutBoard 与 SidebarLayoutPopup
// 的能力子集；不做拖拽与缩略图预览。
func (s *Shell) layoutSection(c *ui.Context, k *settingsKit) {
	k.group(c, "播放栏控件", func() {
		for _, id := range s.playerBarOrderNow() {
			id := id
			if !s.playerBarActionAvailable(id) {
				continue
			}
			label := playerBarActionLabels[id]
			if label == "" {
				continue
			}
			k.row(c, "播放栏 · "+label, "", func() {
				s.layoutMoveButtons(c, k, func(delta int) { s.movePlayerBarAction(id, delta) })
				hidden := s.playerBarHidden[id]
				txt := "隐藏"
				if hidden {
					txt = "显示"
				}
				if pillButton(c, nil, txt, k.t.SurfaceHover, k.t.Text).Clicked() {
					s.togglePlayerBarHidden(id)
					s.refresh()
				}
			})
		}
	})
	k.group(c, "侧栏分组", func() {
		for _, id := range s.sidebarGroupOrderNow() {
			id := id
			label := sidebarGroupLabels[id]
			if label == "" {
				continue
			}
			k.row(c, label, "", func() {
				s.layoutMoveButtons(c, k, func(delta int) { s.moveSidebarGroup(id, delta) })
			})
		}
		k.row(c, "折叠主导航", "折叠后主导航从侧栏隐藏，可用 Ctrl+K 命令面板到达", func() {
			if settingSwitch(c, &s.sidebarNavCollapsed).Changed() {
				s.saveLayout()
				s.refresh()
			}
		})
	})
}

// layoutMoveButtons 画一对「上移 / 下移」小按钮。
func (s *Shell) layoutMoveButtons(c *ui.Context, k *settingsKit, move func(delta int)) {
	if pillButton(c, nil, "上移", k.t.SurfaceHover, k.t.Text).Clicked() {
		move(-1)
		s.refresh()
	}
	if pillButton(c, nil, "下移", k.t.SurfaceHover, k.t.Text).Clicked() {
		move(1)
		s.refresh()
	}
}

// aboutSection 的版本号来自 internal/version（ci-version.py 同步 mygo.json
// 与 VERSION），不再用 go build 的 (devel) 冒充正式版本号。
func (s *Shell) aboutSection(c *ui.Context, k *settingsKit) {
	k.stateRow(c, "版本", version.Display())
	k.stateRow(c, "许可证", "AGPL-3.0（协议层 GPL-3.0 衍生）")
	k.stateRow(c, "版权", "Copyright © 2026 rinnki-L")
	if s.about != "" && s.about != version.Display() {
		k.stateRow(c, "构建信息", briefText(s.about))
	}
}

// diagnosticsSection 对齐上游 CrashRecordsDialog / DiagnosticExportDialog 的
// 语义：记录只留在本机、不自动上传；导出前脱敏并明确转储/限制。
func (s *Shell) diagnosticsSection(c *ui.Context, k *settingsKit) {
	if !s.crashLoaded {
		s.refreshCrashRecords()
	}
	k.group(c, "日志", func() {
		k.row(c, "崩溃记录", "", func() {
			if iconButton(c, iconRefresh, "刷新崩溃记录", "重新读取本地崩溃记录").Clicked() {
				s.refreshCrashRecords()
			}
			count := "共 " + strconv.Itoa(len(s.crashRecords)) + " 条"
			if s.crashErr != "" {
				count = "读取失败：" + briefText(s.crashErr)
			}
			ui.Text(c, count).TextColor(k.t.TextMuted).FontSize(13).SingleLine()
		})
		k.row(c, "导出日志", "", func() {
			if s.exportBusy {
				ui.Text(c, "导出中…").TextColor(k.t.TextMuted).FontSize(13)
				return
			}
			if pillButton(c, nil, "导出日志", k.t.SurfaceHover, k.t.Text).Clicked() {
				s.exportDiagnostic()
			}
		})
		for i, r := range s.crashRecords {
			if i >= 3 {
				break
			}
			rr := r
			label := rr.KindText() + " · " + rr.TimeText() + " · " + rr.Version
			k.row(c, label, "", func() {
				if !rr.HasDump {
					ui.Text(c, "无崩溃转储").TextColor(k.t.TextMuted).FontSize(13).SingleLine()
				}
			})
		}
		if len(s.crashRecords) == 0 && s.crashErr == "" {
			k.row(c, "暂无崩溃记录", "", func() {})
		}
	})
}

// briefText 只保留首行并截断，避免把堆栈或长路径带进界面。
func briefText(s string) string {
	first := strings.SplitN(s, "\n", 2)[0]
	const max = 80
	if len(first) > max {
		return first[:max] + "…"
	}
	return first
}

func (s *Shell) refreshCrashRecords() {
	s.crashLoaded = true
	records, err := diag.ListCrashes()
	if err != nil {
		s.crashErr = err.Error()
		s.crashRecords = nil
		return
	}
	s.crashErr = ""
	s.crashRecords = records
}

// exportDiagnostic 在系统文件对话框里选路径后导出 ZIP。对话框会阻塞到用户
// 操作完成，必须放在 goroutine 里，避免卡住 UI 帧；结果经 s.update 回主线程。
func (s *Shell) exportDiagnostic() {
	s.exportBusy = true
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "导出日志",
			DefaultPath: diag.SuggestedFileName(),
			ButtonLabel: "导出",
		})
		if err == nil && path != "" {
			_, err = diag.Export(path, diag.ExportOptions{
				Notes:          "从设置页导出",
				IncludeLogs:    true,
				IncludeCrashes: true,
			})
		}
		s.update(func() {
			s.exportBusy = false
			switch {
			case err != nil:
				s.notice = "导出日志失败：" + s.briefReason(err)
			case path == "":
				s.notice = "已取消导出日志"
			default:
				s.notice = "日志包已导出：" + path
			}
		})
	}()
}

// traySection 只在接线层提供了偏好读写时出现，避免假入口。
//
// 关闭决策在 main.go：这里只改偏好，下一次关闭主窗才按新值走。
func (s *Shell) traySection(c *ui.Context, k *settingsKit) {
	k.row(c, "最小化到托盘", "", func() {
		// 标签与开关同属一行可点区域，点文字也能切换。
		cb := ui.Checkbox(c, &s.closeToTray, "关闭主窗口时最小化到托盘")
		if cb.Changed() {
			s.setCloseToTray(s.closeToTray)
		}
	})
}

// SetCloseToTray 由接线层在首次关窗选择后同步开关显示。
func (s *Shell) SetCloseToTray(on bool) {
	s.closeToTray = on
	s.refresh()
}

// setCloseToTray 应用并保存开关；失败只提示，不改变已显示的状态。
func (s *Shell) setCloseToTray(on bool) {
	s.closeToTray = on
	save := s.deps.SaveCloseToTray
	if save == nil {
		s.notice = "未接入设置服务：关闭到托盘开关只在本次运行生效"
		return
	}
	if err := save(on); err != nil {
		log.Printf("ui: 保存关闭到托盘偏好失败: %v", err)
		s.notice = "保存「关闭到托盘」设置失败：" + s.briefReason(err)
		return
	}
	if on {
		s.notice = "已开启：关闭主窗口时留在托盘"
		return
	}
	s.notice = "已关闭：关闭主窗口将退出应用"
}

func percentText(v float64) string {
	return strconv.Itoa(int(clampUnit(v)*100+0.5)) + "%"
}

// shortcutSection 列出窗口快捷键 + 已注册的全局快捷键（含冲突/未绑定提示）。
// privacySection 是「隐私与数据」：清空本机搜索历史 / 播放历史。
func (s *Shell) privacySection(c *ui.Context, k *settingsKit) {
	if s.deps.ClearSearchHistory == nil && s.deps.ClearPlayHistory == nil {
		return
	}
	k.group(c, "隐私与数据", func() {
		if s.deps.ClearSearchHistory != nil {
			k.row(c, "搜索历史", "", func() {
				if pillButton(c, nil, "清空", k.t.SurfaceHover, k.t.Text).Clicked() {
					if err := s.deps.ClearSearchHistory(); err != nil {
						s.notice = "清空搜索历史失败：" + s.briefReason(err)
					} else {
						s.history = nil
						s.historyState = stateEmpty
						s.notice = "已清空搜索历史"
					}
					s.refresh()
				}
			})
		}
		if s.deps.ClearPlayHistory != nil {
			k.row(c, "播放历史", "", func() {
				if pillButton(c, nil, "清空", k.t.SurfaceHover, k.t.Text).Clicked() {
					clear := s.deps.ClearPlayHistory
					go func() {
						err := clear()
						s.update(func() {
							if err != nil {
								s.notice = "清空播放历史失败：" + s.briefReason(err)
							} else {
								s.recentGen++
								s.recentRows = nil
								s.recentState = stateEmpty
								s.notice = "已清空播放历史"
							}
							s.refresh()
						})
					}()
				}
			})
		}
	})
}

func (s *Shell) shortcutSection(c *ui.Context, k *settingsKit) {
	k.group(c, "快捷键", func() {
		for i := range shortcutBindings {
			b := shortcutBindings[i]
			if !s.shortcutAvailable(b.action) {
				continue
			}
			action := b.action
			k.row(c, shortcutActionLabel(action), "", func() {
				defLocal := shortcutChoiceDefault(b.action)
				defGlobal := defaultGlobalShortcutMap()[shortcutActionName(action)]
				if b.label != defLocal || s.shortcutGlobal(action) != defGlobal {
					if iconButton(c, iconRefresh, "重置"+shortcutActionLabel(action), "恢复默认按键").Clicked() {
						s.setShortcutBindingAction(action, defMods(b.action), defKey(b.action))
						s.setGlobalShortcut(action, defGlobal)
						s.refresh()
					}
				}
				s.shortcutCell(c, action, false)
				s.shortcutCell(c, action, true)
			})
		}
		if s.deps.ApplyGlobalShortcuts != nil || s.deps.SaveGlobalShortcuts != nil {
			k.row(c, "启用全局快捷键", "", func() {
				if settingSwitch(c, &s.globalShortcutsEnabled).Changed() {
					s.applyGlobalShortcuts()
				}
			})
		}
		if status := s.deps.GlobalShortcuts; status != nil {
			for _, info := range status() {
				gg := info
				k.row(c, gg.Description, "", func() {
					col := k.t.TextMuted
					txt := gg.Accelerator
					if gg.Conflict != "" {
						txt += "  ⚠ " + gg.Conflict
						col = k.t.Danger
					}
					ui.Text(c, txt).FontSize(13).TextColor(col).SingleLine()
				})
			}
		}
		k.row(c, "恢复默认快捷键", "", func() {
			if pillButton(c, nil, "恢复默认", k.t.SurfaceHover, k.t.Text).Clicked() {
				resetShortcutBindings()
				s.globalShortcuts = defaultGlobalShortcutMap()
				s.saveShortcutOverrides(shortcutOverrideMap())
				s.applyGlobalShortcuts()
				s.notice = "快捷键已恢复默认"
				s.refresh()
			}
		})
	})
}

// shortcutCell 画「窗口/全局」按键格；点击进入录制，Esc/Delete 清空。
func (s *Shell) shortcutCell(c *ui.Context, action shortcutAction, global bool) {
	recording := s.shortcutRecording == action && s.shortcutRecordingGlobal == global
	label := shortcutBindingsLabel(action, global)
	if global {
		label = displayAccelerator(s.shortcutGlobal(action))
	}
	text := label
	switch {
	case recording:
		text = "按键盘输入…"
	case text == "":
		text = "点击录制"
	}
	tip := "点击录制，Esc/Delete/Backspace 清除"
	b := ui.ButtonBase(c).Height(30).PaddingX(10).Radius(ControlRadius).Label(text).Tooltip(tip)
	if recording {
		b = b.Background(c.Theme().Accent.Alpha(0.16)).Border(1, c.Theme().Accent)
	} else if b.Hovered() {
		b = b.Background(c.Theme().SurfaceHover)
	}
	if b.Clicked() {
		if recording {
			s.stopShortcutRecording()
		} else {
			s.startShortcutRecording(action, global)
		}
	}
	b.Children(func() {
		col := c.Theme().TextMuted
		if recording {
			col = c.Theme().Accent
		}
		ui.Text(c, text).FontSize(12.5).TextColor(col).SingleLine()
	})
}

// shortcutBindingsLabel 返回动作当前窗口按键的显示标签。
// displayAccelerator 把 CmdOrCtrl 简写成 Ctrl（界面只验 Linux）。
func displayAccelerator(acc string) string {
	return strings.ReplaceAll(acc, "CmdOrCtrl", "Ctrl")
}

func shortcutBindingsLabel(action shortcutAction, _ bool) string {
	for _, b := range shortcutBindings {
		if b.action == action {
			return b.label
		}
	}
	return ""
}

// shortcutChoiceDefault / defMods / defKey 读取动作的默认候选。
func shortcutChoiceDefault(action shortcutAction) string {
	choices := shortcutChoices[action]
	if len(choices) == 0 {
		return ""
	}
	return choices[0].label
}

func defMods(action shortcutAction) ui.Modifiers {
	choices := shortcutChoices[action]
	if len(choices) == 0 {
		return 0
	}
	return choices[0].mods
}

func defKey(action shortcutAction) ui.Key {
	choices := shortcutChoices[action]
	if len(choices) == 0 {
		return ui.KeyUnknown
	}
	return choices[0].key
}

func (s *Shell) saveShortcutOverrides(m map[string]string) {
	save := s.deps.SaveShortcutOverrides
	if save == nil {
		return
	}
	if err := save(m); err != nil {
		log.Printf("ui: 保存快捷键自定义失败: %v", err)
		s.notice = "保存快捷键失败：" + s.briefReason(err)
	}
}
