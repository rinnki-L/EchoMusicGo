package ui

// 字体选择（Cloudy fonts.go / ui_fontpicker.go 的简化版）：用 MyGo 提供的
// 系统字体族列表做一处根级 Font，整窗生效；不打包字体文件，也不做导入。
// 默认空串=系统字体。

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// appFontFamily 是本帧应用的字体族；设置在外观里选择。
var appFontFamily string

// fontLabel 返回字体在设置行里的显示名。
func fontLabel(family string) string {
	if strings.TrimSpace(family) == "" {
		return "跟随系统"
	}
	return family
}

// availableFontFamilies 返回系统字体族名；默认项在最前。
func availableFontFamilies() []string {
	out := []string{""}
	for _, f := range ui.FontFamilies() {
		if f.Name == "" {
			continue
		}
		out = append(out, f.Name)
	}
	return out
}

func (s *Shell) openFontPicker() {
	s.fontOpen = true
	s.refresh()
}

func (s *Shell) closeFontPicker() {
	if s.fontOpen {
		s.fontOpen = false
		s.refresh()
	}
}

// fontPicker 是 Cloudy 字体选择对话框：左侧字体族列表，右侧预览。
func (s *Shell) fontPicker(c *ui.Context) {
	if !s.fontOpen {
		return
	}
	w, h := c.Size()
	ink := s.inkOn(false)
	families := availableFontFamilies()
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.32)).OnClick(func() { s.closeFontPicker() })
		pw, ph := min(float32(560), w-48), min(float32(520), h-80)
		panel := ui.Column(c).Absolute().Left((w - pw) / 2).Top((h - ph) / 2).
			Width(pw).Height(ph).Padding(16).Gap(12)
		s.dialogPane(panel, DialogRadius, false).Children(func() {
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, "字体").FontSize(20).FontWeight(700).Grow(1)
				if iconButton(c, iconClose, "关闭字体选择", "关闭").Clicked() {
					s.closeFontPicker()
				}
			})
			ui.Box(c).FillWidth().Grow(1).Clip().Children(func() {
				ui.Scroll(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for _, family := range families {
							f := family
							row := ui.ButtonBase(c).FillWidth().Height(42).
								Padding(0, 12).Radius(CardRadius).AlignItems(ui.Center).
								Label(fontLabel(f))
							if f == s.fontFamily {
								row = row.Background(s.pal.hover)
							} else if row.Hovered() {
								row = row.Background(s.pal.hover.Alpha(0.6))
							}
							row.Children(func() {
								ui.Text(c, fontLabel(f)).Font(f).FontSize(15).
									FontWeight(500).TextColor(ink.text).Grow(1)
								ui.Text(c, "云音乐 EchoMusic 0123").Font(f).
									FontSize(11.5).TextColor(ink.muted)
							})
							if row.Clicked() {
								s.fontFamily = f
								s.saveUiPrefs()
								s.closeFontPicker()
							}
						}
					})
				})
			})
		})
	})
}
