package ui

// 投屏面板（DLNA/UPnP + AirPlay）。从播放栏的投屏按钮打开，锚定在播放栏
// 右上方。三态：搜索中 / 无设备 / 错误，及设备列表；已连接时顶部显示「正在
// 投放」横幅与断开入口。状态每帧从 deps.Cast.State() 读取（廉价快照），投屏/
// 搜索期间请求持续重绘以刷新进度。AirPlay 仅支持 RAOP/AirPlay 1；仅 AirPlay 2
// 或 FairPlay 的设备会列入但标「不支持」，不伪造可用。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// CastDevice 是一台可投放设备（界面视图模型）。
type CastDevice struct {
	ID        string
	Name      string
	Detail    string
	Protocol  string
	Available bool
	Resolving bool
}

// CastState 是投屏状态快照（界面视图模型）。
type CastState struct {
	Searching  bool
	Err        string
	Devices    []CastDevice
	Active     bool
	Connecting bool
	DeviceName string
	Playing    bool
	Position   time.Duration
	Duration   time.Duration
	Volume     float64
	HasMedia   bool
}

// CastDeps 是投屏能力注入；nil 时不显示投屏入口。
type CastDeps struct {
	Refresh       func()
	StopDiscovery func()
	State         func() CastState
	Connect       func(id string)
	Disconnect    func()
}

// shellCast 是投屏面板的界面状态。
type shellCast struct {
	castOpen bool
}

// castState 读取当前投屏快照；未接入时返回零值。
func (s *Shell) castState() CastState {
	if s.deps.Cast == nil || s.deps.Cast.State == nil {
		return CastState{}
	}
	return s.deps.Cast.State()
}

// toggleCastPanel 打开/关闭投屏面板，并在打开时启动搜索。
func (s *Shell) toggleCastPanel() {
	s.castOpen = !s.castOpen
	d := s.deps.Cast
	if d != nil {
		if s.castOpen && d.Refresh != nil {
			d.Refresh()
		}
		if !s.castOpen && d.StopDiscovery != nil && !s.castState().Active {
			d.StopDiscovery()
		}
	}
	s.refresh()
}

// closeCastPanel 只关闭（用于点面板外/关闭按钮），不重新打开。
func (s *Shell) closeCastPanel() {
	if !s.castOpen {
		return
	}
	s.castOpen = false
	if d := s.deps.Cast; d != nil && d.StopDiscovery != nil && !s.castState().Active {
		d.StopDiscovery()
	}
	s.refresh()
}

// castBarButton 是播放栏上的投屏按钮：投屏中时图标用 accent 色。
func (s *Shell) castBarButton(c *ui.Context) ui.Element {
	t := c.Theme()
	st := s.castState()
	tip := "投屏到设备"
	if st.Active {
		tip = "正在投屏到「" + st.DeviceName + "」（点击管理）"
	}
	b := ui.ButtonBase(c).Width(32).Height(32).Padding(0).Radius(RadiusSmall).Label("投屏").Tooltip(tip)
	if b.Hovered() {
		b = b.Background(ui.RGBA(128, 128, 128, 0.14))
	}
	color := t.TextMuted
	if b.Hovered() {
		color = t.Text
	}
	if st.Active {
		color = t.Accent
	}
	b = b.Children(func() {
		ui.Icon(c, iconCast).Size(20, 20).TextColor(color)
	})
	if b.Clicked() {
		s.toggleCastPanel()
	}
	return b
}

// castPanel 画出投屏面板。
func (s *Shell) castPanel(c *ui.Context) {
	if !s.castOpen || s.deps.Cast == nil {
		return
	}
	st := s.castState()
	w, h := c.Size()
	ink := s.inkOn(false)
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).OnClick(func() { s.closeCastPanel() })
		panel := ui.Column(c).Absolute().Right(20).Bottom(104).Width(360).Padding(16).Gap(12)
		s.pane(panel, CardRadius, false).Children(func() {
			s.castHeader(c, ink)
			if st.Active {
				s.castActiveBanner(c, ink, st)
			}
			s.castBody(c, ink, st)
			ui.Text(c, "支持 DLNA/UPnP 与 AirPlay 1（RAOP）设备；AirPlay 2 / FairPlay 暂不支持。").
				FontSize(11).TextColor(ink.faint)
		})
	})
	if st.Searching || st.Connecting || st.Active {
		c.Invalidate()
	}
}

func (s *Shell) castHeader(c *ui.Context, ink paneInk) {
	d := s.deps.Cast
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Icon(c, iconCast).Size(18, 18).TextColor(ink.text)
		ui.Text(c, "投屏到设备").FontSize(14).FontWeight(700).TextColor(ink.text).Grow(1)
		if d != nil && d.Refresh != nil {
			if iconButtonColor(c, iconRefresh, "刷新设备", "重新搜索设备", ink.muted).Clicked() {
				d.Refresh()
			}
		}
		if iconButtonColor(c, iconClose, "关闭投屏", "关闭投屏面板", ink.muted).Clicked() {
			s.closeCastPanel()
		}
	})
}

func (s *Shell) castActiveBanner(c *ui.Context, ink paneInk, st CastState) {
	d := s.deps.Cast
	ui.Row(c).FillWidth().Padding(10, 12).Radius(ControlRadius).Gap(10).AlignItems(ui.Center).
		Background(selectedTone(c.Theme().Accent)).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "正在投放到「"+st.DeviceName+"」").FontSize(13).FontWeight(600).TextColor(ink.text).SingleLine()
			state := "已暂停"
			if st.Playing {
				state = "播放中"
			}
			if st.Duration > 0 {
				state += " · " + formatClock(st.Position) + " / " + formatClock(st.Duration)
			}
			ui.Text(c, state).FontSize(11).TextColor(ink.muted)
		})
		if d != nil && d.Disconnect != nil {
			btn := ui.ButtonBase(c).Height(28).PaddingX(10).Radius(ControlRadius).Label("断开")
			if btn.Hovered() {
				btn = btn.Background(ink.press)
			}
			btn = btn.Children(func() {
				ui.Text(c, "断开").FontSize(12).TextColor(ink.text)
			})
			if btn.Clicked() {
				d.Disconnect()
				s.refresh()
			}
		}
	})
}

func (s *Shell) castBody(c *ui.Context, ink paneInk, st CastState) {
	switch {
	case st.Err != "":
		ui.Column(c).FillWidth().Padding(20, 16).Gap(6).Center().Children(func() {
			ui.Icon(c, iconNote).Size(40, 40).TextColor(ink.muted).Opacity(0.5)
			ui.Text(c, "搜索失败："+st.Err).FontSize(12).TextColor(ink.muted).TextAlign(ui.Center)
		})
	case st.Connecting:
		ui.Text(c, "正在连接设备…").FontSize(12).TextColor(ink.muted).Padding(10, 8)
	case st.Searching && len(st.Devices) == 0:
		ui.Row(c).FillWidth().Padding(10, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconRadio).Size(16, 16).TextColor(ink.muted)
			ui.Text(c, "正在搜索局域网设备…").FontSize(12).TextColor(ink.muted)
		})
	case len(st.Devices) == 0:
		ui.Column(c).FillWidth().Padding(16, 12).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconCast).Size(40, 40).TextColor(ink.muted).Opacity(0.5)
			ui.Text(c, "未找到可投放设备").FontSize(13).TextColor(ink.text)
			ui.Text(c, "确认设备与本机在同一 Wi-Fi，并已开启 DLNA / AirPlay").FontSize(11).
				TextColor(ink.muted).TextAlign(ui.Center)
		})
	default:
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			for i := range st.Devices {
				s.castDeviceRow(c, ink, st, st.Devices[i])
			}
		})
	}
}

func (s *Shell) castDeviceRow(c *ui.Context, ink paneInk, st CastState, dev CastDevice) {
	d := s.deps.Cast
	active := st.Active && st.DeviceName == dev.Name
	row := ui.ButtonBase(c).FillWidth().Height(48).Padding(8, 10).Radius(ControlRadius).
		Gap(10).AlignItems(ui.Center).Label(dev.Name)
	if row.Hovered() && dev.Available && !active {
		row = row.Background(ink.hover)
	}
	sub := dev.Detail
	if dev.Resolving {
		sub = "解析中…"
	}
	if sub == "" {
		sub = dev.Protocol
	}
	row = row.Children(func() {
		ui.Icon(c, iconCast).Size(18, 18).TextColor(ink.muted)
		ui.Column(c).Grow(1).Gap(1).Justify(ui.Center).Children(func() {
			ui.Text(c, dev.Name).FontSize(13).TextColor(ink.text).SingleLine()
			ui.Text(c, sub).FontSize(11).TextColor(ink.muted).SingleLine()
		})
		switch {
		case active:
			ui.Text(c, "投放中").FontSize(11).TextColor(c.Theme().Accent)
		case dev.Resolving:
			ui.Text(c, "…").FontSize(12).TextColor(ink.faint)
		case dev.Available:
			ui.Text(c, "连接").FontSize(12).TextColor(ink.muted)
		case !dev.Available:
			ui.Text(c, "不支持").FontSize(11).TextColor(ink.faint)
		}
	})
	if row.Clicked() && dev.Available && !active && d != nil && d.Connect != nil {
		d.Connect(dev.ID)
		s.refresh()
	}
}
