package ui

// 账号/协议相关的模态对话框：
//   - 用户协议（首次启动）：对照上游 Shell/UserAgreementDialog.qml，同意后
//     持久化标记，不同意则退出；不关闭遮罩点击（必须明确选择）。
//   - 登录已过期：对照上游 Account/AuthExpiredDialog.qml，鉴权失效时弹出
//     引导重新登录，可「稍后再说」或「去登录」。
//
// 另外把 briefReason 收敛为 Shell 方法：所有错误文案都经过这里，顺带在
// 鉴权失效（loggedIn 且错误 kind=authentication）时打开过期引导，避免逐个
// 调用点接线。

import (
	"errors"
	"log"

	"github.com/egoist/mygo/ui"

	"probe/apierr"
)

// briefReason 在返回简要原因前，先判断是否登录态过期并弹引导。
func (s *Shell) briefReason(err error) string {
	s.noteAuthError(err)
	return briefReason(err)
}

// noteAuthError 检测「已登录但鉴权失效」的错误并打开过期引导；返回是否命中。
// 已登录才弹，避免把「请先登录」误报成「登录已过期」。
func (s *Shell) noteAuthError(err error) bool {
	if err == nil || !s.loggedIn {
		return false
	}
	var ae *apierr.ApiError
	if !errors.As(err, &ae) || ae.Kind != apierr.KindAuthentication {
		return false
	}
	if s.authExpiredDismissed {
		return true
	}
	if !s.authExpiredOpen {
		s.authExpiredOpen = true
		// 开机自启动可能已把主窗藏进托盘；登录过期是必须让用户看到的异步
		// 遮罩，这里请求主窗重新显示。状态更新走 update，避免后台错误处理的
		// goroutine 直接操作窗口。
		if s.deps.ShowMain != nil {
			show := s.deps.ShowMain
			s.update(func() { show() })
		}
	}
	return true
}

// userAgreementSections 是用户协议正文（措辞对齐项目 AGPL-3.0 许可与缓存行为）。
var userAgreementSections = []struct{ Title, Body string }{
	{"项目性质", "本程序是酷狗音乐第三方客户端，非官方产品。如需完整功能体验，请使用官方客户端。"},
	{"使用范围", "本项目面向个人学习和技术研究。软件的使用、修改与再分发遵循 AGPL-3.0 协议，请勿用于违法行为。"},
	{"版权内容", "本项目通过公开接口获取音乐数据，所有音乐内容版权归原平台及版权方所有。使用过程中产生的缓存数据应在 24 小时内清除。"},
	{"免责条款", "开发者不对因使用本项目导致的任何直接或间接损失承担责任，包括但不限于数据丢失、设备故障、法律纠纷等。"},
	{"法律责任", "您应遵守所在地区的法律法规使用本项目。因违法使用导致的一切法律后果由使用者自行承担。"},
	{"版权尊重", "请尊重音乐创作者和平台的劳动成果，支持正版音乐。本项目不接受任何商业合作、广告或捐赠。"},
	{"争议处理", "如版权方对本项目有异议，请通过 GitHub Issues 联系开发者，我们将及时处理。"},
}

// acceptAgreement 记录同意并持久化；失败只记日志，不阻断使用。
func (s *Shell) acceptAgreement() {
	s.agreementOpen = false
	s.agreementAccepted = true
	if s.deps.SaveUserAgreement != nil {
		accepted := true
		go func() {
			if err := s.deps.SaveUserAgreement(accepted); err != nil {
				log.Printf("ui: 保存用户协议标记失败: %v", err)
			}
		}()
	}
}

// declineAgreement 是「不同意并退出」：清除遮罩并请求退出进程。
func (s *Shell) declineAgreement() {
	s.agreementOpen = false
	if s.deps.Quit != nil {
		s.deps.Quit()
	}
}

// dismissAuthExpired 关掉过期引导（稍后再说），并抑制后续错误反复弹窗，
// 直到重新登录 / 退出登录时复位。
func (s *Shell) dismissAuthExpired() {
	s.authExpiredOpen = false
	s.authExpiredDismissed = true
}

// authExpiredLogin 关掉引导并打开登录遮罩（去登录）；抑制标记留到登录成功复位。
func (s *Shell) authExpiredLogin() {
	s.authExpiredOpen = false
	s.authExpiredDismissed = true
	s.openLogin()
}

// StartupNeedsAttention 报告启动阶段是否有必须让用户看到的主窗遮罩（首次
// 用户协议 / 登录过期）。开机自启动不能把这类窗口直接藏进托盘。
func (s *Shell) StartupNeedsAttention() bool {
	return s != nil && (s.agreementOpen || s.authExpiredOpen)
}

// userAgreementDialog 画用户协议对话框；未打开时是空操作。
func (s *Shell) userAgreementDialog(c *ui.Context) {
	if !s.agreementOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.34))
		pw := min(float32(600), w-48)
		ph := min(float32(520), h-64)
		panel := ui.Column(c).Absolute().Left((w - pw) / 2).Top((h - ph) / 2).
			Width(pw).Height(ph).Padding(22).Gap(10)
		s.dialogPane(panel, DialogRadius, false).Children(func() {
			ui.Text(c, "用户条款").FontSize(20).FontWeight(700)
			ui.Text(c, "首次使用前请阅读并同意以下条款。").
				FontSize(12).TextColor(t.TextMuted)
			ui.Scroll(c).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					for _, sec := range userAgreementSections {
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							ui.Text(c, sec.Title).FontSize(13.5).FontWeight(600)
							ui.Text(c, sec.Body).FontSize(12.5).TextColor(t.TextMuted).Wrap()
						})
					}
				})
			})
			ui.Text(c, "点击「同意并继续」即表示您已阅读并接受以上全部条款。").
				FontSize(12).TextColor(t.TextMuted).Wrap()
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if pillButton(c, nil, "不同意并退出", t.SurfaceHover, t.Danger).Clicked() {
					s.declineAgreement()
				}
				if primaryButton(c, "同意并继续").Clicked() {
					s.acceptAgreement()
				}
			})
		})
	})
}

// authExpiredDialog 画「登录已过期」引导框；未打开时是空操作。
func (s *Shell) authExpiredDialog(c *ui.Context) {
	if !s.authExpiredOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.34))
		pw, ph := min(float32(420), w-48), float32(220)
		panel := ui.Column(c).Absolute().Left((w - pw) / 2).Top((h - ph) / 2).
			Width(pw).Height(ph).Padding(22).Gap(10)
		s.dialogPane(panel, DialogRadius, false).Children(func() {
			ui.Text(c, "登录已过期").FontSize(20).FontWeight(700)
			ui.Text(c, "您的登录信息已失效，为了您的账号安全，请重新登录。").
				FontSize(13.5).TextColor(t.TextMuted).Wrap()
			ui.Spacer(c).Grow(1)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if pillButton(c, nil, "稍后再说", t.SurfaceHover, t.Text).Clicked() {
					s.dismissAuthExpired()
				}
				if primaryButton(c, "去登录").Clicked() {
					s.authExpiredLogin()
				}
			})
		})
	})
}
