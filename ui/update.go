package ui

// 设置页的「更新」：显示 MyGo updater 插件的状态（是否可自更新、自动检查/
// 自动下载开关、上次检查、可用版本），按钮打开插件自己的原生更新窗。
// 真正的检查、下载、校验、替换与重启都在插件里；这里只读状态和写偏好。

import (
	"log"
	"time"

	"github.com/egoist/mygo/ui"
)

// UpdateStatus 是更新状态的一次快照（接线层从 MyGo updater 插件读取）。
type UpdateStatus struct {
	// Enabled 为 false 表示这份副本不能自更新：开发构建，或由系统包
	// 管理器安装（deb/rpm），更新跟随包管理器。
	Enabled      bool
	AutoCheck    bool
	AutoDownload bool
	// Available 是上次检查发现的新版本号；空串表示没有（或已跳过）。
	Available string
	// LastCheck 是上次成功检查的时间；零值表示还没检查过。
	LastCheck time.Time
}

// RefreshUpdateStatus 由接线层在更新状态变化后调用：后台检查完成、用户在
// 更新窗里回答（安装/稍后/跳过）或改了「自动下载」。只触发设置页重绘。
func (s *Shell) RefreshUpdateStatus() { s.refresh() }

func (s *Shell) updateSection(c *ui.Context, k *settingsKit) {
	if s.deps.UpdateStatus == nil && s.deps.CheckUpdates == nil {
		return
	}
	var st UpdateStatus
	if s.deps.UpdateStatus != nil {
		st = s.deps.UpdateStatus()
	}
	// 开关显示以插件里落盘的偏好为准：每帧同步一次，用户在更新窗里勾选
	// 「自动下载」后回到设置页也能看到。
	s.autoUpdate = st.AutoCheck
	s.autoDownload = st.AutoDownload

	k.group(c, "更新", func() {
		k.row(c, "自动检查更新", "", func() {
			cb := ui.Checkbox(c, &s.autoUpdate, "启动后与每 24 小时查询 GitHub Releases")
			if cb.Changed() {
				s.setAutoUpdate(s.autoUpdate)
			}
		})
		if st.Enabled {
			k.row(c, "自动下载并安装", "", func() {
				cb := ui.Checkbox(c, &s.autoDownload, "后台发现新版本时直接下载，下次启动生效")
				if cb.Changed() {
					s.setAutoDownload(s.autoDownload)
				}
			})
		}
		if st.Available != "" {
			k.row(c, "可用版本", "v"+st.Available+" 已发布", func() {
				if pillButton(c, nil, "查看更新", k.t.SurfaceHover, k.t.Text).Clicked() {
					s.openUpdateWindow()
				}
			})
		}
		k.row(c, "检查更新", updateLastCheckText(st.LastCheck), func() {
			if primaryButton(c, "立即检查").Clicked() {
				s.openUpdateWindow()
			}
		})
		if !st.Enabled {
			ui.Text(c, "当前副本不能自更新：开发构建或由系统包管理器安装，更新跟随包管理器。").
				TextColor(k.t.TextMuted).FontSize(CaptionSize).Wrap().
				Margin(4, 20, 12, 20)
		}
	})
}

// openUpdateWindow 打开插件自己的原生更新窗；开发构建/包管理器副本里，
// 窗口会直接说明为什么不能更新。
func (s *Shell) openUpdateWindow() {
	if s.deps.CheckUpdates == nil {
		s.notice = "未接入更新检查"
		s.refresh()
		return
	}
	s.deps.CheckUpdates()
}

func (s *Shell) setAutoUpdate(on bool) {
	if s.deps.SetAutoUpdate == nil {
		s.notice = "未接入更新服务：开关只在本次运行生效"
		return
	}
	if err := s.deps.SetAutoUpdate(on); err != nil {
		log.Printf("ui: 保存自动检查更新失败: %v", err)
		s.autoUpdate = !on
		s.notice = "保存「自动检查更新」失败：" + s.briefReason(err)
		return
	}
	if on {
		s.notice = "已开启自动检查更新"
	} else {
		s.notice = "已关闭自动检查更新"
	}
}

func (s *Shell) setAutoDownload(on bool) {
	if s.deps.SetAutoDownload == nil {
		s.notice = "未接入更新服务：开关只在本次运行生效"
		return
	}
	if err := s.deps.SetAutoDownload(on); err != nil {
		log.Printf("ui: 保存自动下载更新失败: %v", err)
		s.autoDownload = !on
		s.notice = "保存「自动下载并安装」失败：" + s.briefReason(err)
		return
	}
	if on {
		s.notice = "已开启自动下载：后台发现新版本会直接安装，下次启动生效"
	} else {
		s.notice = "已关闭自动下载"
	}
}

func updateLastCheckText(t time.Time) string {
	if t.IsZero() {
		return "还没有检查过"
	}
	return "上次检查 " + t.Local().Format("2006-01-02 15:04")
}
