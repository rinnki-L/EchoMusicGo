package ui

// 首次关窗询问框：应用内自绘，风格与 Cloudy 对话框一致。
//
// 关闭主窗时由 window.go 调 ShowClosePrompt；用户选定后经 ShellDeps.CloseChoice
// 回到窗口层（最小化到托盘 / 直接退出），并记住选择。

import "github.com/egoist/mygo/ui"

// ShowClosePrompt 打开首次关窗询问（重复调用不叠加）。
func (s *Shell) ShowClosePrompt() {
	if s.closePromptOpen {
		return
	}
	s.closePromptOpen = true
	s.refresh()
}

func (s *Shell) chooseClose(minimize bool) {
	if !s.closePromptOpen {
		return
	}
	s.closePromptOpen = false
	s.refresh()
	if s.deps.CloseChoice != nil {
		s.deps.CloseChoice(minimize)
	}
}

// closePrompt 画首次关窗询问框；未打开时是空操作。
func (s *Shell) closePrompt(c *ui.Context) {
	if !s.closePromptOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.34))
		pw, ph := min(float32(420), w-48), float32(236)
		panel := ui.Column(c).Absolute().Left((w - pw) / 2).Top((h - ph) / 2).
			Width(pw).Height(ph).Padding(22).Gap(10)
		s.dialogPane(panel, DialogRadius, false).Children(func() {
			ui.Text(c, "关闭窗口").FontSize(20).FontWeight(700)
			ui.Text(c, "关闭主窗口时怎么处理？").FontSize(13.5).TextColor(t.TextMuted)
			ui.Text(c, "选择后会记住，可在设置 → 窗口行为里修改。").
				FontSize(12).TextColor(t.TextMuted).Wrap()
			ui.Spacer(c).Grow(1)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if pillButton(c, nil, "直接关闭", t.SurfaceHover, t.Danger).Clicked() {
					s.chooseClose(false)
				}
				if primaryButton(c, "最小化到托盘").Clicked() {
					s.chooseClose(true)
				}
			})
		})
	})
}
