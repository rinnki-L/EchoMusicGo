package ui

// Cloudy 设置页的行控件（AGPL-3.0，取自 Cloudy internal/app/ui_settings.go
// 的 settingsKit 与 ui_settings_pages.go 的 settingSwitch）：分组卡片、
// 48 高的设置行、开关、分段选择、值与下拉、动作按钮。
//
// docs/ui.md：一组是一个圆角 20 的卡片，行间 1px hairline，行高 48，
// 名字 14/500、说明 12.5 muted，控件在行尾；危险动作红色。

import "github.com/egoist/mygo/ui"

type settingsKit struct {
	c    *ui.Context
	t    *ui.Theme
	rows int
}

// newSettingsKit 开始一页设置。每组自己重置行序号（分隔线只画在组内的
// 第二行起）。
func (s *Shell) settingsKit(c *ui.Context) *settingsKit {
	return &settingsKit{c: c, t: c.Theme()}
}

// group 是带标题的设置卡片。标题 12.5/600 muted，卡片 20 圆角 + hairline。
func (k *settingsKit) group(title string, rows func()) {
	ui.Text(k.c, title).FontSize(12.5).FontWeight(600).
		TextColor(k.t.TextMuted).Margin(18, 0, 8, 16)
	card := ui.Column(k.c).FillWidth().Background(k.t.Surface).
		Radius(PaneRadius).Border(0.5, k.t.Border)
	card.Children(func() { k.rows = 0; rows() })
}

// row 是一个设置项：名字 + 说明 + 行尾控件。
func (k *settingsKit) row(label, desc string, control func()) {
	k.rowOf(label, desc, false, control)
}

// stateRow 是一个只读状态：值直接显示在行尾，而非控件。
func (k *settingsKit) stateRow(label, value string) {
	k.rowOf(label, "", false, func() {
		ui.Text(k.c, value).FontSize(14).TextColor(k.t.TextMuted).
			SingleLine().Tooltip(value)
	})
}

// sub 是上一项的子行，左侧多一条竖线表示从属（Cloudy settingsKit.sub）。
func (k *settingsKit) sub(label, desc string, control func()) {
	k.rowOf(label, desc, true, control)
}

func (k *settingsKit) rowOf(label, desc string, subRow bool, control func()) {
	first := k.rows == 0
	k.rows++
	left := float32(20)
	if subRow {
		left = 48
	}
	row := ui.Row(k.c).FillWidth().MinHeight(48).
		Padding(4, 20, 4, left).Gap(16).AlignItems(ui.Center)
	row.Draw(func(p *ui.Painter, b ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: b.X + left, Y: b.Y, W: b.W - 2*left, H: 1}, k.t.Border.Alpha(0.75), 0)
		}
		if subRow {
			p.Fill(ui.Rect{X: b.X + 30, Y: b.Y + 16, W: 2, H: b.H - 32}, k.t.Border, 1)
		}
	})
	row.Children(func() {
		ui.Column(k.c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(k.c, label).FontSize(14).FontWeight(500).Shrink(1).MinWidth(0)
			if desc != "" {
				ui.Text(k.c, desc).FontSize(12.5).TextColor(k.t.TextMuted).LineHeight(1.4)
			}
		})
		ui.Row(k.c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(control)
	})
}

// settingSwitch 是 Cloudy 的开关：MyGo 的 Switch 带系统观感，外面再套一层
// 32 高的命中区；Changed 由调用方处理。
func settingSwitch(c *ui.Context, on *bool) ui.Element {
	return ui.Switch(c, on).Label("开关")
}

// settingPick 是几个短选项共用的分段控件（Cloudy 只有这一个分段控件）。
func (k *settingsKit) pick(name string, selected *int, labels ...string) bool {
	return cloudySegmentedNamed(k.c, name, selected, labels...)
}

// settingValue 是行尾的只读值。
func settingValue(c *ui.Context, value string) {
	ui.Text(c, value).FontSize(14).TextColor(c.Theme().TextMuted).SingleLine()
}

// settingChoose 是「值 + ⌄」：点按打开一个选择（动作由调用方给出）。
// label 同时供 Tester 无障碍定位，默认与显示值一致。
func settingChoose(c *ui.Context, value string, action func()) ui.Element {
	b := ui.ButtonBase(c).Height(32).PaddingX(12).Gap(8).Radius(ControlRadius).
		AlignItems(ui.Center).Label(value)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	if action != nil {
		b = b.OnClick(action)
	}
	b.Children(func() {
		ui.Text(c, value).FontSize(14).TextColor(c.Theme().TextMuted).SingleLine()
		ui.Icon(c, iconChevronDown).Size(14, 14).TextColor(c.Theme().TextMuted)
	})
	return b
}

// settingButton 是行尾的动作按钮；danger 用主题的危险色并置于组末。
func settingButton(c *ui.Context, label string, danger bool) ui.Element {
	t := c.Theme()
	bg := t.SurfaceHover
	fg := t.Text
	if danger {
		bg = t.Danger.Alpha(0.14)
		fg = t.Danger
	}
	b := ui.ButtonBase(c).Height(32).PaddingX(14).Radius(ControlRadius).
		Background(bg).TextColor(fg).Label(label)
	b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg) })
	return b
}

// accentSwatch 是外观里的强调色圆点；选中时描一圈 accent。
func accentSwatch(c *ui.Context, color, selected ui.Color, label string) ui.Element {
	b := ui.Box(c).Size(28, 28).Radius(999).Background(color).
		Label(label).Tooltip(label)
	if selected.A != 0 {
		b = b.Border(2, selected)
	}
	return b
}
