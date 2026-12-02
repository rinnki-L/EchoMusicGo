package ui

// Cloudy 的轻量菜单：一组行，pane 表面，点击外面关闭。Submenu/搜索/
// 液体生长留给后续；先覆盖账号/歌曲这类短菜单。

import "github.com/egoist/mygo/ui"

type cloudyMenuItem struct {
	Label  string
	Icon   *ui.SVG
	Danger bool
	Do     func()
}

type cloudyMenuState struct {
	open  bool
	x, y  float32
	items []cloudyMenuItem
}

func (s *Shell) openCloudyMenu(x, y float32, items []cloudyMenuItem) {
	s.menu = cloudyMenuState{open: true, x: x, y: y, items: items}
	s.refresh()
}

func (s *Shell) closeCloudyMenu() {
	if s.menu.open {
		s.menu.open = false
		s.refresh()
	}
}

func (s *Shell) cloudyMenu(c *ui.Context) {
	if !s.menu.open {
		return
	}
	w, h := c.Size()
	const width, rowH, pad = float32(210), float32(34), float32(4)
	height := float32(len(s.menu.items))*rowH + pad*2
	x := clampF(float64(s.menu.x), 8, float64(w-width-8))
	y := s.menu.y
	if y+height > h-8 {
		y = h - height - 8
	}
	if y < 8 {
		y = 8
	}
	ink := s.inkOn(false)
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			OnClick(func() { s.closeCloudyMenu() })
		panel := ui.Column(c).Absolute().Left(float32(x)).Top(y).Width(width).
			Padding(pad).Gap(2)
		s.pane(panel, CardRadius, false).Children(func() {
			for _, item := range s.menu.items {
				it := item
				row := ui.ButtonBase(c).FillWidth().Height(rowH).Padding(0, 10).
					Gap(8).Radius(RadiusSmall).AlignItems(ui.Center).Label(it.Label)
				if row.Hovered() {
					row = row.Background(s.pal.hover)
				}
				color := ink.text
				if it.Danger {
					color = c.Theme().Danger
				}
				row = row.TextColor(color)
				row.Children(func() {
					if it.Icon != nil {
						ui.Icon(c, it.Icon).Size(16, 16).TextColor(color)
					}
					ui.Text(c, it.Label).FontSize(13).TextColor(color).SingleLine()
				})
				if row.Clicked() {
					s.closeCloudyMenu()
					if it.Do != nil {
						it.Do()
					}
				}
			}
		})
	})
}
