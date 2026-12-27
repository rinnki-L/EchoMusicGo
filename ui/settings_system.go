package ui

// 系统集成设置：Linux 开机自启开关（写 ~/.config/autostart 的 .desktop）。
// 状态以自启动文件本身为准（懒加载一次，切换后回读真实状态）。

import (
	"log"

	"github.com/egoist/mygo/ui"
)

func (s *Shell) autostartSection(c *ui.Context, k *settingsKit) {
	if s.deps.AutostartEnabled == nil || s.deps.SetAutostart == nil {
		return
	}
	if !s.autostartLoaded {
		s.autostartEnabled = s.deps.AutostartEnabled()
		s.autostartLoaded = true
	}
	k.group(c, "系统", func() {
		k.row(c, "开机自启", "登录桌面后在后台启动本应用", func() {
			if settingSwitch(c, &s.autostartEnabled).Changed() {
				if err := s.deps.SetAutostart(s.autostartEnabled); err != nil {
					log.Printf("ui: 设置开机自启失败: %v", err)
					s.autostartEnabled = s.deps.AutostartEnabled()
					s.notice = "设置开机自启失败：" + briefReason(err)
				}
				s.refresh()
			}
		})
	})
}
