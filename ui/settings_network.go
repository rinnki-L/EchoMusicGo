package ui

// 网络增强设置：DoH 解析与系统代理读取开关（apiutil.Client 的可选功能）。
// 默认关闭；状态懒加载一次，切换失败回读真实状态。诚实说明：DoH 用固定
// Cloudflare 端点做 JSON 查询；系统代理优先环境变量、其次 Linux gsettings。

import (
	"log"

	"github.com/egoist/mygo/ui"
)

func (s *Shell) networkSection(c *ui.Context, k *settingsKit) {
	if s.deps.DoHEnabled == nil && s.deps.SystemProxyEnabled == nil {
		return
	}
	if !s.netDohLoaded {
		if s.deps.DoHEnabled != nil {
			s.netDohEnabled = s.deps.DoHEnabled()
		}
		s.netDohLoaded = true
	}
	if !s.netProxyLoaded {
		if s.deps.SystemProxyEnabled != nil {
			s.netProxyEnabled = s.deps.SystemProxyEnabled()
		}
		s.netProxyLoaded = true
	}
	k.group(c, "网络", func() {
		if s.deps.SetDoH != nil {
			k.row(c, "DoH 解析", "用 DNS over HTTPS 解析域名（默认 Cloudflare）", func() {
				if settingSwitch(c, &s.netDohEnabled).Changed() {
					if err := s.deps.SetDoH(s.netDohEnabled); err != nil {
						log.Printf("ui: 设置 DoH 失败: %v", err)
						if s.deps.DoHEnabled != nil {
							s.netDohEnabled = s.deps.DoHEnabled()
						}
						s.notice = "设置 DoH 失败：" + briefReason(err)
					}
					s.refresh()
				}
			})
		}
		if s.deps.SetSystemProxy != nil {
			k.row(c, "使用系统代理", "读取环境变量或 Linux gsettings 的代理配置", func() {
				if settingSwitch(c, &s.netProxyEnabled).Changed() {
					if err := s.deps.SetSystemProxy(s.netProxyEnabled); err != nil {
						log.Printf("ui: 设置系统代理失败: %v", err)
						if s.deps.SystemProxyEnabled != nil {
							s.netProxyEnabled = s.deps.SystemProxyEnabled()
						}
						s.notice = "设置系统代理失败：" + briefReason(err)
					}
					s.refresh()
				}
			})
		}
	})
}
