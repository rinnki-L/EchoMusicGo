package ui

// W5：登录遮罩的密码登录 / 手机验证码登录表单与状态机。
//
// 网络请求全部在 goroutine，结果经 update 回主线程；迟到结果按 loginGen、
// loginMethod 丢弃。凭证由 services 落盘，界面只刷新账号态；密码与验证码
// 不写日志、不显示在错误文案里。

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/api/loginkit"
	"probe/domain"
)

// smsCountdownSeconds 对齐上游 LoginSmsPanel 的 60 秒重发冷却。
const smsCountdownSeconds = 60

// resetLoginFormState 清空密码/验证码表单的临时状态。只在 UI 线程调用。
func (s *Shell) resetLoginFormState() {
	s.closeVerification()
	s.stopSMSCountdown()
	s.loginUser = ""
	s.loginPassword = ""
	s.loginError = ""
	s.loginBusy = false
	s.smsMobile = ""
	s.smsCode = ""
	s.smsError = ""
	s.smsSending = false
	s.smsBusy = false
	s.smsCountdown = 0
	s.smsCandidates = nil
	s.smsPendingUser = 0
}

// submitPasswordLogin 提交账号密码登录。
func (s *Shell) submitPasswordLogin() {
	if s.loginBusy {
		return
	}
	username := strings.TrimSpace(s.loginUser)
	password := s.loginPassword
	if username == "" || password == "" {
		s.loginError = "请输入用户名和密码"
		return
	}
	dep := s.deps.LoginMethods.PasswordLogin
	if dep == nil {
		s.loginError = "未接入密码登录服务"
		return
	}
	s.loginBusy = true
	s.loginError = ""
	gen := s.loginGen
	go func() {
		auth, err := dep(context.Background(), username, password)
		s.update(func() {
			if gen != s.loginGen || !s.loginOpen || s.loginMethod != methodPassword {
				return
			}
			s.loginBusy = false
			if err != nil {
				if eventID, ok := challengeEventID(err); ok {
					// 登录请求被 SSA 挑战拦截：保留用户名/密码供「已完成，重试」。
					s.beginSSAVerification(eventID)
					return
				}
				log.Printf("ui: 密码登录失败: %v", err)
				s.loginError = "登录失败：" + s.briefReason(err)
				return
			}
			if auth == nil {
				s.loginError = "登录服务未返回账号信息"
				return
			}
			s.loginPassword = ""
			s.applyLoginAuthorization(auth)
		})
	}()
}

// sendSMSCode 发送手机验证码并开始 60 秒倒计时。
func (s *Shell) sendSMSCode() {
	if s.smsSending || s.smsCountdown > 0 {
		return
	}
	mobile := strings.TrimSpace(s.smsMobile)
	if !loginkit.ValidMobile(mobile) {
		s.smsError = "请输入正确的手机号码"
		return
	}
	dep := s.deps.LoginMethods.SendSMSCode
	if dep == nil {
		s.smsError = "未接入短信登录服务"
		return
	}
	s.smsSending = true
	s.smsError = ""
	gen := s.loginGen
	go func() {
		err := dep(context.Background(), mobile)
		s.update(func() {
			if gen != s.loginGen || !s.loginOpen || s.loginMethod != methodSMS {
				return
			}
			s.smsSending = false
			if err != nil {
				log.Printf("ui: 发送验证码失败: %v", err)
				s.smsError = "发送验证码失败：" + s.briefReason(err)
				return
			}
			s.smsCountdown = smsCountdownSeconds
			s.startSMSCountdown()
		})
	}()
}

// submitSMSLogin 提交验证码登录；userID 非 nil 表示从多账号候选里选定账号。
func (s *Shell) submitSMSLogin(userID *uint64) {
	if s.smsBusy {
		return
	}
	mobile := strings.TrimSpace(s.smsMobile)
	code := strings.TrimSpace(s.smsCode)
	if !loginkit.ValidMobile(mobile) || code == "" {
		s.smsError = "请输入手机号码和验证码"
		return
	}
	dep := s.deps.LoginMethods.SMSLogin
	if dep == nil {
		s.smsError = "未接入短信登录服务"
		return
	}
	s.smsBusy = true
	s.smsError = ""
	gen := s.loginGen
	go func() {
		result, err := dep(context.Background(), mobile, code, userID)
		s.update(func() {
			if gen != s.loginGen || !s.loginOpen || s.loginMethod != methodSMS {
				return
			}
			s.smsBusy = false
			if err != nil {
				if eventID, ok := challengeEventID(err); ok {
					// 验证码登录也可能被 SSA 挑战拦截；保留手机号/验证码与已选账号。
					s.beginSSAVerification(eventID)
					return
				}
				log.Printf("ui: 验证码登录失败: %v", err)
				s.smsError = "登录失败：" + s.briefReason(err)
				s.smsPendingUser = 0
				return
			}
			if result == nil {
				s.smsError = "登录服务未返回结果"
				return
			}
			if result.UserID == 0 && len(result.Candidates) > 0 {
				s.smsCandidates = result.Candidates
				s.smsPendingUser = 0
				s.smsError = ""
				return
			}
			if result.UserID == 0 || result.Token == "" {
				s.smsError = "登录服务未返回有效账号"
				return
			}
			s.applyLoginAuthorization(&domain.LoginAuthorization{
				UserID:    result.UserID,
				Token:     result.Token,
				Nickname:  result.Nickname,
				AvatarURL: result.AvatarURL,
			})
		})
	}()
}

// selectSMSAccount 在多账号候选里选择一行并提交登录。
func (s *Shell) selectSMSAccount(index int) {
	if index < 0 || index >= len(s.smsCandidates) {
		return
	}
	s.smsPendingUser = s.smsCandidates[index].UserID
	userID := s.smsPendingUser
	s.submitSMSLogin(&userID)
}

// resetSMSCandidates 返回手机号+验证码输入态；同时作废在途的候选登录请求，
// 避免用户已经返回重填后迟到的成功结果突然把账号登进去。
func (s *Shell) resetSMSCandidates() {
	s.loginGen++
	s.smsCandidates = nil
	s.smsPendingUser = 0
	s.smsError = ""
	s.smsBusy = false
}

// startSMSCountdown 每秒递减；到 0 自动停。只在 UI 线程调用/停止。
func (s *Shell) startSMSCountdown() {
	s.stopSMSCountdown()
	stop := make(chan struct{})
	s.smsCountdownStop = stop
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
			s.update(func() {
				if s.smsCountdownStop != stop {
					return
				}
				if s.smsCountdown > 0 {
					s.smsCountdown--
				}
				if s.smsCountdown == 0 {
					close(stop)
					s.smsCountdownStop = nil
				}
			})
		}
	}()
}

// stopSMSCountdown 停止倒计时；重复调用安全。
func (s *Shell) stopSMSCountdown() {
	if s.smsCountdownStop != nil {
		close(s.smsCountdownStop)
		s.smsCountdownStop = nil
	}
}

// applyLoginAuthorization 是密码/验证码登录成功的统一落点：设置登录态并作废
// 旧账号在途请求，复用二维码登录的 applyAuthorizedLogin。
func (s *Shell) applyLoginAuthorization(auth *domain.LoginAuthorization) {
	if auth == nil {
		s.loginError = "登录服务未返回账号信息"
		return
	}
	s.closeVerification()
	s.stopLoginPoll()
	s.login = loginAuthorized
	s.applyAuthorizedLogin(&domain.QrAuthorization{
		UserID:    auth.UserID,
		Token:     auth.Token,
		Nickname:  auth.Nickname,
		AvatarURL: auth.AvatarURL,
	})
}

// loginPasswordForm 画账号密码登录表单。
func (s *Shell) loginPasswordForm(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "账号登录").FontSize(cloudySectionLargeSize).FontWeight(700)
	ui.Text(c, "可能需要安全验证").TextColor(t.TextMuted).FontSize(CaptionSize)
	user := ui.TextInput(c, &s.loginUser).Placeholder("用户名").Label("用户名").Width(320)
	password := ui.TextInput(c, &s.loginPassword).Placeholder("密码").Label("密码").Width(320).Password()
	if s.loginError != "" {
		ui.Text(c, s.loginError).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
	}
	if s.loginBusy {
		ui.Text(c, "登录中…").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	if primaryButton(c, "立即登录").Clicked() || password.Submitted() || user.Submitted() {
		s.submitPasswordLogin()
	}
}

// loginSMSForm 画验证码登录表单或多账号候选列表。
func (s *Shell) loginSMSForm(c *ui.Context) {
	t := c.Theme()
	if len(s.smsCandidates) > 0 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "选择账号").FontSize(cloudySectionLargeSize).FontWeight(700).Grow(1)
			if ui.Button(c, "返回").Clicked() {
				s.resetSMSCandidates()
			}
		})
		if s.smsError != "" {
			ui.Text(c, s.smsError).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
		}
		for i, candidate := range s.smsCandidates {
			label := candidate.Nickname
			if candidate.Username != "" && candidate.Username != candidate.Nickname {
				label = fmt.Sprintf("%s（%s）", candidate.Nickname, candidate.Username)
			}
			idx := i
			userID := candidate.UserID
			if s.smsPendingUser == userID && s.smsBusy {
				label += " · 登录中"
			}
			if ui.Button(c, label).Disabled(s.smsBusy).Clicked() {
				s.selectSMSAccount(idx)
			}
		}
		return
	}
	ui.Text(c, "验证码登录").FontSize(cloudySectionLargeSize).FontWeight(700)
	ui.Text(c, "无需密码，快捷安全").TextColor(t.TextMuted).FontSize(CaptionSize)
	ui.TextInput(c, &s.smsMobile).Placeholder("手机号码").Label("手机号码").Width(320)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		code := ui.TextInput(c, &s.smsCode).Placeholder("验证码").Label("验证码").Grow(1)
		countdown := s.smsCountdown > 0
		sendLabel := "获取验证码"
		if countdown {
			sendLabel = fmt.Sprintf("%ds", s.smsCountdown)
		}
		send := ui.Button(c, sendLabel).Disabled(s.smsSending || countdown || s.smsBusy)
		if send.Clicked() {
			s.sendSMSCode()
		}
		if code.Submitted() && !s.smsBusy {
			s.submitSMSLogin(nil)
		}
	})
	if s.smsError != "" {
		ui.Text(c, s.smsError).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
	}
	label := "立即登录"
	if s.smsBusy {
		label = "登录中…"
	}
	if primaryButton(c, label).Disabled(s.smsBusy || s.smsSending).Clicked() {
		s.submitSMSLogin(nil)
	}
}
