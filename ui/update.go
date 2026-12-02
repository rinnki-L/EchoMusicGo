package ui

// 设置页的「检查更新」：调用注入的 CheckUpdate（services.UpdateService 适配），
// 显示当前/最新版本；有更新时给「打开下载页」。不做自动安装。

import (
	"context"
	"log"

	"github.com/egoist/mygo/ui"
)

// UpdateInfo 是一次更新检查的界面 view model。
type UpdateInfo struct {
	Current   string
	Latest    string
	PageURL   string
	Notes     string
	Available bool
}

func (s *Shell) checkUpdate() {
	if s.updateBusy {
		return
	}
	if s.deps.CheckUpdate == nil {
		s.updateState = stateUnavailable
		s.updateErr = "未接入更新检查"
		s.refresh()
		return
	}
	fetch := s.deps.CheckUpdate
	s.updateBusy = true
	s.updateState = stateLoading
	s.updateErr = ""
	s.refresh()
	go func() {
		info, err := fetch(context.Background())
		s.update(func() {
			s.updateBusy = false
			if err != nil {
				log.Printf("ui: 更新检查失败: %v", err)
				s.updateState = stateError
				s.updateErr = briefReason(err)
				s.refresh()
				return
			}
			s.updateInfo = info
			s.updateState = stateLoaded
			s.refresh()
		})
	}()
}

func (s *Shell) updateSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		cloudySectionTitle(c, "检查更新")
		ui.Text(c, "从 GitHub Releases 查询最新版本；有更新时打开下载页手动安装（不自动替换程序）。").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		if s.deps.CheckUpdate == nil {
			ui.Text(c, "未接入更新检查").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if s.updateBusy {
			ui.Text(c, "检查中…").TextColor(t.TextMuted).FontSize(CaptionSize)
		} else if pillButton(c, nil, "检查更新", c.Theme().SurfaceHover, c.Theme().Text).Clicked() {
			s.checkUpdate()
		}
		if s.updateState == stateError && s.updateErr != "" {
			ui.Text(c, "检查失败："+s.updateErr).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if s.updateInfo != nil {
			info := s.updateInfo
			ui.Text(c, "当前版本 v"+info.Current+" · 最新 v"+info.Latest).
				TextColor(t.TextMuted).FontSize(CaptionSize)
			if info.Available {
				ui.Row(c).Gap(8).Children(func() {
					ui.Text(c, "发现新版本").FontSize(CaptionSize)
					if s.deps.OpenExternal != nil && info.PageURL != "" {
						if primaryButton(c, "打开下载页").Clicked() {
							if err := s.deps.OpenExternal(info.PageURL); err != nil {
								s.notice = "打开下载页失败：" + briefReason(err)
								s.refresh()
							}
						}
					}
				})
			} else {
				ui.Text(c, "已是最新版本").TextColor(t.TextMuted).FontSize(CaptionSize)
			}
		}
	})
}
