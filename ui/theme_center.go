package ui

// 主题中心（W4）：纯客户端内置主题预设 + 自定义背景图片。
//
// 预设只组合「亮/暗模式 + 强调色」，不下载任何资源；自定义背景把用户
// 选择的图片按 cover 铺满窗口，并按当前亮/暗主题加一层遮罩保证文字可读。
// 只做基础载入与适配，不提供裁剪编辑器（见设置页说明）。

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// themePreset 是一个内置主题预设。accent 为空串表示 Cloudy 默认红；
// theme 取 system/light/dark。
type themePreset struct {
	key, name, desc string
	accent, theme   string
}

// themePresets 是主题中心的内置预设；顺序即展示顺序。
var themePresets = []themePreset{
	{key: "classic", name: "经典红", desc: "跟随系统 · Cloudy 红", accent: "", theme: "system"},
	{key: "midnight", name: "午夜蓝", desc: "深色 · 海蓝", accent: "#3D7BD9", theme: "dark"},
	{key: "dawn", name: "晨光陶土", desc: "浅色 · 陶土", accent: "#D97757", theme: "light"},
	{key: "forest", name: "森林绿", desc: "跟随系统 · 青草", accent: "#4E9E60", theme: "system"},
	{key: "violet", name: "紫罗兰夜", desc: "深色 · 紫罗兰", accent: "#7C5CD6", theme: "dark"},
	{key: "rose", name: "玫瑰日", desc: "浅色 · 玫瑰", accent: "#D6608E", theme: "light"},
}

// themeCenterSection 是设置页末尾的「主题中心」分组：预设卡片 + 自定义背景。
func (s *Shell) themeCenterSection(c *ui.Context, k *settingsKit) {
	k.group(c, "主题中心", func() {
		k.rowWrap(c, "主题预设", "纯客户端预设，只改亮暗与强调色", func() {
			for _, preset := range themePresets {
				p := preset
				themePresetCard(c, p, s.themePresetActive(p), func() {
					s.applyThemePreset(p)
				})
			}
		})
		k.rowWrap(c, "自定义背景", "图片按 cover 铺满窗口，暗/亮主题自动加遮罩；未做裁剪编辑器", func() {
			if s.themeBgLoading {
				ui.Text(c, "加载中…").TextColor(k.t.TextMuted).FontSize(12)
				return
			}
			if s.themeBg != nil {
				ui.Image(c, s.themeBg).Size(96, 54).Fit(ui.Cover).Radius(RadiusSmall)
			}
			if pillButton(c, nil, "选择图片", k.t.SurfaceHover, k.t.Text).Clicked() {
				s.chooseThemeBackground()
			}
			if s.themeBgPath != "" {
				if dangerButton(c, "清除").Clicked() {
					s.clearThemeBackground()
				}
			}
			if s.themeBgErr != "" {
				ui.Text(c, "背景不可用："+s.themeBgErr).FontSize(11.5).
					TextColor(k.t.TextMuted).Wrap()
			}
		})
	})
}

// themePresetCard 画一张主题预设卡：渐变预览 + 名称 + 说明，选中描 accent。
func themePresetCard(c *ui.Context, p themePreset, active bool, do func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Width(136).Height(94).Padding(9).Gap(6).
		Radius(CardRadius).AlignItems(ui.Start).Label(p.name)
	bg := t.SurfaceHover
	if active {
		bg = t.Accent.Alpha(0.14)
	}
	b = b.Background(bg)
	if active {
		b = b.Border(1.5, t.Accent)
	}
	b = b.Children(func() {
		accent := themePresetAccent(p, t.Dark)
		base := paletteFor(presetDark(p, t.Dark)).bg
		ui.Box(c).FillWidth().Height(32).Radius(RadiusSmall).
			Draw(func(painter *ui.Painter, r ui.Rect) {
				painter.FillGradient(r, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{At: 0, Color: base},
						{At: 0.55, Color: base.Mix(accent, 0.55)},
						{At: 1, Color: accent},
					},
				}, RadiusSmall)
			})
		ui.Text(c, p.name).FontSize(13).FontWeight(600).MaxLines(1)
		ui.Text(c, p.desc).FontSize(10.5).TextColor(t.TextMuted).MaxLines(1)
	})
	if b.Clicked() {
		do()
	}
}

// presetDark 返回预设对应的暗色状态；system 跟随当前主题。
func presetDark(p themePreset, currentDark bool) bool {
	switch normalizeThemeMode(p.theme) {
	case 1:
		return false
	case 2:
		return true
	default:
		return currentDark
	}
}

// themePresetAccent 把预设色转成当前暗色状态下的可读强调色；空串用默认红。
func themePresetAccent(p themePreset, dark bool) ui.Color {
	if c := parseAccent(p.accent); c.A != 0 {
		return accentFor(c, dark)
	}
	return paletteFor(dark).accent
}

// themePresetActive 判断当前外观是否与预设一致（亮暗 + 强调色）。
func (s *Shell) themePresetActive(p themePreset) bool {
	if normalizeThemeMode(p.theme) != s.themeMode {
		return false
	}
	return strings.EqualFold(normalizeAccentPref(p.accent), normalizeAccentPref(s.accentHex))
}

// applyThemePreset 应用并保存内置主题预设。
func (s *Shell) applyThemePreset(p themePreset) {
	s.themeMode = normalizeThemeMode(p.theme)
	s.themePick = s.themeMode
	s.accentHex = normalizeAccentPref(p.accent)
	s.saveAppearance()
	s.notice = "已应用主题「" + p.name + "」"
	s.refresh()
}

// themeSurface 返回带背景时的半透明表面色；无自定义背景时保持原色。
func (s *Shell) themeSurface(base ui.Color) ui.Color {
	if s.themeBg == nil {
		return base
	}
	return base.Alpha(0.86)
}

// themeBackground 在窗口最底层画背景图与亮/暗遮罩。
func (s *Shell) themeBackground(c *ui.Context) {
	if s.themeBg == nil {
		return
	}
	w, h := c.Size()
	ui.Image(c, s.themeBg).Absolute().Left(0).Top(0).Width(w).Height(h).
		Fit(ui.Cover).IgnoreInput(true)
	scrim := ui.RGBA(255, 255, 255, 0.70)
	if s.pal.dark {
		scrim = ui.RGBA(8, 8, 10, 0.56)
	}
	ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
		Background(scrim).IgnoreInput(true)
}

// ensureThemeBackground 在偏好里的背景路径变化时异步解码一次。
func (s *Shell) ensureThemeBackground() {
	path := strings.TrimSpace(s.themeBgPath)
	if path == "" {
		s.themeBg = nil
		s.themeBgLoadedPath = ""
		return
	}
	if s.themeBgLoading || s.themeBgLoadedPath == path {
		return
	}
	s.themeBgGen++
	gen := s.themeBgGen
	s.themeBgLoading = true
	s.themeBgErr = ""
	go func() {
		bmp, err := loadThemeBackgroundFile(path)
		s.update(func() {
			if gen != s.themeBgGen {
				return
			}
			s.themeBgLoading = false
			if err != nil {
				log.Printf("ui: 自定义背景加载失败: %v", err)
				s.themeBg = nil
				s.themeBgLoadedPath = ""
				s.themeBgErr = s.briefReason(err)
				return
			}
			s.themeBg = bmp
			s.themeBgLoadedPath = path
			s.themeBgErr = ""
			s.refresh()
		})
	}()
}

// loadThemeBackgroundFile 读取并缩放背景图，避免超大原图常驻内存。
// 先 Stat 限制文件大小，避免把几百 MB 的文件整个读进内存才失败。
func loadThemeBackgroundFile(path string) (*ui.Bitmap, error) {
	const maxBytes = 64 << 20
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("不是普通图片文件")
	}
	if info.Size() <= 0 || info.Size() > maxBytes {
		return nil, fmt.Errorf("背景图片为空或超过 64 MB")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	bmp, err := ui.DecodeBitmapScaled(data, 2560)
	if err != nil {
		return nil, fmt.Errorf("不是可识别的图片：%w", err)
	}
	return bmp, nil
}

// chooseThemeBackground 选图片 -> 解码成功后才保存偏好，坏文件不落盘。
func (s *Shell) chooseThemeBackground() {
	if s.themeBgLoading {
		return
	}
	s.themeBgLoading = true
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:       "选择背景图片",
			ButtonLabel: "使用",
			Filters: []mygo.FileFilter{{
				Name:       "图片",
				Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "gif"},
				MIMETypes:  []string{"image/*"},
			}},
		})
		if err != nil {
			s.update(func() {
				s.themeBgLoading = false
				s.notice = "打开图片选择器失败：" + s.briefReason(err)
				s.refresh()
			})
			return
		}
		if len(paths) == 0 {
			s.update(func() {
				s.themeBgLoading = false
				s.notice = "已取消选择背景图片"
				s.refresh()
			})
			return
		}
		path := strings.TrimSpace(paths[0])
		bmp, derr := loadThemeBackgroundFile(path)
		s.update(func() {
			s.themeBgLoading = false
			if derr != nil {
				log.Printf("ui: 自定义背景解码失败: %v", derr)
				s.notice = "背景图片不可用：" + s.briefReason(derr)
				s.refresh()
				return
			}
			s.themeBgPath = path
			s.themeBg = bmp
			s.themeBgLoadedPath = path
			s.themeBgErr = ""
			if save := s.deps.SaveThemeBackground; save != nil {
				if err := save(path); err != nil {
					log.Printf("ui: 保存自定义背景失败: %v", err)
					s.notice = "背景已应用，但保存失败：" + s.briefReason(err)
					s.refresh()
					return
				}
			}
			s.notice = "已应用自定义背景：" + filepath.Base(path)
			s.refresh()
		})
	}()
}

// clearThemeBackground 清除背景并保存空路径。
func (s *Shell) clearThemeBackground() {
	s.themeBgPath = ""
	s.themeBg = nil
	s.themeBgLoadedPath = ""
	s.themeBgErr = ""
	if save := s.deps.SaveThemeBackground; save != nil {
		if err := save(""); err != nil {
			log.Printf("ui: 清除自定义背景失败: %v", err)
			s.notice = "清除背景失败：" + s.briefReason(err)
			s.refresh()
			return
		}
	}
	s.notice = "已清除自定义背景"
	s.refresh()
}
