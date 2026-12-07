package ui

// 设置页：默认音质 / 音量 / 外观 / 只读信息。外观按 Cloudy 的亮/暗/
// 跟随系统和强调色（8 色 + 桌面 + 封面 + 自定义取色盘），页面里不放假入口。
//
// 音质选择立即落盘（deps.SetQuality），下一次取址生效；音量复用播放栏的
// 链路（Slider 改动即 SetVolume，松手后 SaveVolume）。

import (
	"log"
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
		s.notice = "保存默认音质失败：" + briefReason(err) +
			"。本次运行仍按「" + qualityLabel(q) + "」取址"
		return
	}
	s.notice = "默认音质已设为「" + qualityLabel(q) + "」，下一次取址生效"
}

func (s *Shell) settingsPage(c *ui.Context) {
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		cloudyHeadingActions(c, "设置", "音质、音量、账号与窗口")
		pageScroll(c, 4, func() {
			k := s.settingsKit(c)
			// 外观 → 播放 → 歌词 → 窗口 → 关于，按 Cloudy 设置分类排列。
			s.appearanceSection(c, k)
			k.group(c, "播放", func() {
				s.qualitySection(c, k)
				s.volumeSection(c, k)
				s.playbackBehaviorSection(c, k)
			})
			k.group(c, "歌词", func() {
				s.lyricSkinSection(c, k)
				s.convertSection(c, k)
				if s.deps.ToggleDesktopLyrics != nil {
					s.desktopLyricSection(c, k)
				}
			})
			s.infoSection(c, k)
			if s.hasAccountSecurityDeps() {
				s.accountSecuritySection(c, c.Theme())
			}
			if s.deps.LoadCloseToTray != nil || s.deps.SaveCloseToTray != nil {
				k.group(c, "窗口行为", func() {
					s.traySection(c, k)
					s.windowSection(c, k)
				})
			} else if s.deps.ToggleMini != nil || s.deps.ToggleDesktopLyrics != nil {
				k.group(c, "窗口", func() { s.windowSection(c, k) })
			}
			// 关于与诊断放在最后：既有测试的点击坐标依赖前面区块的位置，
			// 追加在末尾不会把托盘/窗口开关挤出可视区。
			s.privacySection(c, k)
			k.group(c, "关于", func() { s.aboutSection(c, k) })
			s.diagnosticsSection(c, c.Theme())
			s.updateSection(c, c.Theme())
			s.shortcutSection(c, c.Theme())
		})
	})
}

// appearanceSection 是 Cloudy「外观」：跟随系统 / 亮 / 暗 + 强调色。
// 切换立即生效并落盘（deps.LoadAppearance/SaveAppearance 存在时）。
func (s *Shell) appearanceSection(c *ui.Context, k *settingsKit) {
	k.group(c, "外观", func() {
		k.row(c, "主题", "跟随系统时随桌面亮暗变化", func() {
			if k.pick(c, "主题", &s.themePick, "跟随系统", "亮色", "暗色") {
				s.chooseTheme(s.themePick)
			}
		})
		k.rowWrap(c, "强调色", "默认网易云红；可选桌面、封面或自定义", func() {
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
		k.row(c, "液态玻璃", "关闭后面板与播放栏改用实色，减少透明合成开销。", func() {
			if settingSwitch(c, &s.glassOff).Changed() {
				s.saveUiPrefs()
				s.refresh()
			}
		})
		k.row(c, "动效", "完整保留全部动效；简洁只留颜色淡入；关闭则不动画。", func() {
			if k.pick(c, "动效", &s.motionLevel, "完整", "简洁", "关闭") {
				s.saveUiPrefs()
				s.refresh()
			}
		})
		k.row(c, "字体", "选择应用字体；默认跟随系统。", func() {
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
func (s *Shell) saveUiPrefs() {
	save := s.deps.SaveUiPrefs
	if save == nil {
		s.notice = "界面设置只在本次运行生效"
		return
	}
	if err := save(s.glassOff, s.motionLevel, s.fontFamily, s.detailSort); err != nil {
		log.Printf("ui: 保存界面偏好失败: %v", err)
		s.notice = "保存界面设置失败：" + briefReason(err)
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
		s.notice = "保存外观设置失败：" + briefReason(err)
	}
}

// lyricSkinSection 是歌词皮肤：只改歌词高亮与桌面歌词配色，选中即保存。
func (s *Shell) lyricSkinSection(c *ui.Context, k *settingsKit) {
	k.row(c, "歌词皮肤", "只改歌词高亮与歌词窗口的配色，不影响主题。", func() {
		if k.pick(c, "歌词皮肤", &s.lyricSkinPick, lyricSkinLabels()...) {
			s.chooseLyricSkin(lyricSkinAt(s.lyricSkinPick).key)
		}
	})
	k.stateRow(c, "当前状态", "当前："+lyricSkinLabel(s.lyricSkin))
}

// chooseLyricSkin 立即应用并保存歌词皮肤。
func (s *Shell) chooseLyricSkin(key string) {
	key = normalizeLyricSkin(key)
	s.lyricSkin = key
	s.lyricSkinPick = lyricSkinIndex(key)
	save := s.deps.SaveLyricSkin
	if save == nil {
		s.notice = "歌词皮肤只在本次运行生效"
		return
	}
	if err := save(key); err != nil {
		log.Printf("ui: 保存歌词皮肤失败: %v", err)
		s.notice = "保存歌词皮肤失败：" + briefReason(err)
	}
}

// convertSection 是简繁转换设置：一个档位选择（关闭/简→繁/…），选中即保存。
func (s *Shell) convertSection(c *ui.Context, k *settingsKit) {
	k.row(c, "简繁转换", "把歌词按所选档位转换，选中即保存；关闭时保持原文。", func() {
		if k.pick(c, "简繁转换", &s.convertPick, convertLabels...) {
			s.chooseConvertPick(s.convertPick)
		}
	})
	k.stateRow(c, "当前状态", "当前："+convertLabel(s.convertProfile))
}

// desktopLyricSection 是桌面歌词字号设置，调整后立即生效并落盘。
func (s *Shell) desktopLyricSection(c *ui.Context, k *settingsKit) {
	k.row(c, "桌面歌词字号", "调整独立桌面歌词窗口的主行大小。", func() {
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
}

func (s *Shell) qualitySection(c *ui.Context, k *settingsKit) {
	k.row(c, "默认音质", "选中即保存，下一次取址生效；该曲目没有此档时自动降级。", func() {
		// 档位较多（酷狗官方 6 档），用下拉而不是分段控件，避免挤爆行宽。
		var btn ui.Element
		btn = settingChoose(c, qualityLabel(s.quality), func() {
			bd := btn.Bounds()
			s.openQualityMenu(bd.X, bd.Y+bd.H+4)
		})
	})
	k.stateRow(c, "当前状态", "当前："+qualityLabel(s.quality))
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

// playbackBehaviorSection 是「启动恢复上次播放 / 切歌淡入淡出」两个开关。
func (s *Shell) playbackBehaviorSection(c *ui.Context, k *settingsKit) {
	k.row(c, "启动恢复上次播放", "重新打开应用时恢复上次的播放队列与进度。", func() {
		if settingSwitch(c, &s.playbackResume).Changed() {
			s.savePlaybackBehavior()
			s.refresh()
		}
	})
	k.row(c, "切歌淡入淡出", "切歌与暂停时音量平滑淡入淡出。", func() {
		if settingSwitch(c, &s.playbackFade).Changed() {
			if s.deps.SetPlaybackFade != nil {
				s.deps.SetPlaybackFade(s.playbackFade)
			}
			s.savePlaybackBehavior()
			s.refresh()
		}
	})
}

func (s *Shell) savePlaybackBehavior() {
	save := s.deps.SavePlaybackBehavior
	if save == nil {
		return
	}
	if err := save(s.playbackResume, s.playbackFade); err != nil {
		log.Printf("ui: 保存播放行为失败: %v", err)
		s.notice = "保存播放行为失败：" + briefReason(err)
	}
}

func (s *Shell) volumeSection(c *ui.Context, k *settingsKit) {
	k.row(c, "音量", "拖动立即生效，松手后保存。", func() {
		vol := ui.Slider(c, &s.volume, 0, 1).Width(180).Label("音量")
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
		ui.Text(c, percentText(s.volume)).TextColor(c.Theme().TextMuted).FontSize(CaptionSize)
	})
}

func (s *Shell) infoSection(c *ui.Context, k *settingsKit) {
	dir, library := "未接入", "未接入"
	if s.deps.StorageInfo != nil {
		if s.storageDir != "" {
			dir = s.storageDir
		}
		if s.storageLib != "" {
			library = s.storageLib
		}
	}
	account := "未接入"
	if s.accountKnown {
		account = "未登录"
		if s.loggedIn {
			account = s.nickname
			if account == "" {
				account = "已登录"
			}
		}
	}
	k.group(c, "存储与账号", func() {
		s.infoRowCopy(c, k.t, "存储目录", dir)
		s.infoRowCopy(c, k.t, "资料库文件", library)
		s.infoRow(c, k.t, "当前账号", account)
	})
}

func (s *Shell) infoRow(c *ui.Context, t *ui.Theme, label, value string) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Text(c, label).Width(96).TextColor(t.TextMuted).FontSize(CaptionSize)
		ui.Text(c, value).FontSize(CaptionSize).Wrap().Grow(1)
	})
}

// infoRowCopy 与 infoRow 相同，但在接入 CopyText 且值是真实路径时多一个「复制」按钮。
func (s *Shell) infoRowCopy(c *ui.Context, t *ui.Theme, label, value string) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(96).TextColor(t.TextMuted).FontSize(CaptionSize)
		ui.Text(c, value).FontSize(CaptionSize).Wrap().Grow(1)
		if s.deps.CopyText != nil && value != "" && value != "未接入" {
			if iconButton(c, iconImport, "复制"+label, "复制"+label).Clicked() {
				if err := s.deps.CopyText(value); err != nil {
					s.notice = "复制" + label + "失败：" + briefReason(err)
				} else {
					s.notice = "已复制" + label
				}
				s.refresh()
			}
		}
	})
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
func (s *Shell) diagnosticsSection(c *ui.Context, t *ui.Theme) {
	if !s.crashLoaded {
		s.refreshCrashRecords()
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "诊断").FontSize(SectionSize).Bold()
		ui.Text(c, "日志与崩溃记录只保存在本机，不会自动上传；导出内容经脱敏处理。").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconRefresh, "刷新崩溃记录", "重新读取本地崩溃记录").Clicked() {
				s.refreshCrashRecords()
			}
			count := "共 " + strconv.Itoa(len(s.crashRecords)) + " 条崩溃记录"
			if s.crashErr != "" {
				count = "读取失败：" + briefText(s.crashErr)
			}
			ui.Text(c, count).TextColor(t.TextMuted).FontSize(CaptionSize).Grow(1)
			label := "导出诊断包"
			if s.exportBusy {
				label = "导出中…"
			}
			if ui.Button(c, label).Label("导出诊断包").Clicked() && !s.exportBusy {
				s.exportDiagnostic()
			}
		})

		for i, r := range s.crashRecords {
			if i >= 3 {
				break
			}
			line := r.KindText() + " · " + r.TimeText() + " · " + r.Version
			if !r.HasDump {
				line += " · 无崩溃转储，可导出已有材料"
			}
			ui.Text(c, line).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if len(s.crashRecords) == 0 && s.crashErr == "" {
			ui.Text(c, "暂无崩溃记录").TextColor(t.TextMuted).FontSize(CaptionSize)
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
			Title:       "导出诊断包",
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
				s.notice = "导出诊断包失败：" + briefReason(err)
			case path == "":
				s.notice = "已取消导出诊断包"
			default:
				s.notice = "诊断包已导出：" + path
			}
		})
	}()
}

// traySection 只在接线层提供了偏好读写时出现，避免假入口。
//
// 关闭决策在 main.go：这里只改偏好，下一次关闭主窗才按新值走。
func (s *Shell) traySection(c *ui.Context, k *settingsKit) {
	k.row(c, "最小化到托盘",
		"开启后只隐藏窗口，音乐继续播放；真正退出走托盘菜单的「退出」。",
		func() {
			// 标签与开关同属一行可点区域，点文字也能切换。
			cb := ui.Checkbox(c, &s.closeToTray, "关闭主窗口时最小化到托盘")
			if cb.Changed() {
				s.setCloseToTray(s.closeToTray)
			}
		})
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
		s.notice = "保存「关闭到托盘」设置失败：" + briefReason(err)
		return
	}
	if on {
		s.notice = "已开启：关闭主窗口时留在托盘"
		return
	}
	s.notice = "已关闭：关闭主窗口将退出应用"
}

// windowSection 只在接线层提供了窗口动作时出现，避免假入口。
func (s *Shell) windowSection(c *ui.Context, k *settingsKit) {
	k.row(c, "独立窗口", "迷你播放器与桌面歌词是独立窗口，可在这里开合。", func() {
		if s.deps.ToggleMini != nil {
			if iconButton(c, iconPictureInPicture, "迷你播放器", "打开迷你播放器").Clicked() {
				s.deps.ToggleMini()
			}
		}
		if s.deps.ToggleDesktopLyrics != nil {
			if iconButton(c, iconLyrics, "桌面歌词", "打开桌面歌词").Clicked() {
				s.deps.ToggleDesktopLyrics()
			}
		}
	})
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
			k.row(c, "搜索历史", "清除本机保存的搜索关键词", func() {
				if pillButton(c, nil, "清空", k.t.SurfaceHover, k.t.Text).Clicked() {
					if err := s.deps.ClearSearchHistory(); err != nil {
						s.notice = "清空搜索历史失败：" + briefReason(err)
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
			k.row(c, "播放历史", "清除本机记录的播放历史", func() {
				if pillButton(c, nil, "清空", k.t.SurfaceHover, k.t.Text).Clicked() {
					clear := s.deps.ClearPlayHistory
					go func() {
						err := clear()
						s.update(func() {
							if err != nil {
								s.notice = "清空播放历史失败：" + briefReason(err)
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

func (s *Shell) shortcutSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "快捷键").FontSize(SectionSize).Bold()
		ui.Text(c, "窗口内快捷键（输入框聚焦时不触发），点右侧可自定义：").
			TextColor(t.TextMuted).FontSize(CaptionSize)
		for i := range shortcutBindings {
			i := i
			b := shortcutBindings[i]
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, shortcutActionLabel(b.action)).FontSize(13).TextColor(t.TextMuted).Grow(1)
				var btn ui.Element
				btn = settingChoose(c, b.label, func() {
					bd := btn.Bounds()
					s.openShortcutMenu(i, bd.X, bd.Y+bd.H+4)
				})
			})
		}
		if s.deps.GlobalShortcuts == nil {
			return
		}
		global := s.deps.GlobalShortcuts()
		if len(global) == 0 {
			return
		}
		ui.Text(c, "全局快捷键（应用在后台也生效）：").
			TextColor(t.TextMuted).FontSize(CaptionSize)
		for _, g := range global {
			line := g.Accelerator + "    " + g.Description
			col := t.TextMuted
			if g.Conflict != "" {
				line += "    ⚠ " + g.Conflict
				col = t.Danger
			}
			ui.Text(c, line).TextColor(col).FontSize(CaptionSize).Wrap()
		}
	})
}

// openShortcutMenu 打开某条窗口快捷键的可选按键菜单。
func (s *Shell) openShortcutMenu(idx int, x, y float32) {
	if idx < 0 || idx >= len(shortcutBindings) {
		return
	}
	action := shortcutBindings[idx].action
	current := shortcutBindings[idx].label
	items := make([]cloudyMenuItem, 0, len(shortcutChoices[action]))
	for _, ch := range shortcutChoices[action] {
		ch := ch
		label := ch.label
		if label == current {
			label = "✓ " + label
		}
		items = append(items, cloudyMenuItem{Label: label, Do: func() {
			s.saveShortcutOverrides(setShortcutBinding(idx, ch))
			s.refresh()
		}})
	}
	s.openCloudyMenu(x, y, items)
}

func (s *Shell) saveShortcutOverrides(m map[string]string) {
	save := s.deps.SaveShortcutOverrides
	if save == nil {
		return
	}
	if err := save(m); err != nil {
		log.Printf("ui: 保存快捷键自定义失败: %v", err)
		s.notice = "保存快捷键失败：" + briefReason(err)
	}
}
