package ui

// W6：登录 SSA 安全验证浮层与状态机。
//
// 登录端点返回 challenge（apierr.KindChallenge）时，界面暂停登录表单，弹出
// 验证浮层：先 get_verify_info 拿 provider/说明，再按验证类型分流：
//   - tencent（v_type 23）：本机回环页面 + 系统浏览器打开，浏览器回执经
//     sidedt/verify_user_info 提交；不内嵌 WebView，也不伪造成功。
//   - sms（v_type 32）：输入酷狗下发的短信验证码提交。
//   - login（38）：提示先在酷狗客户端完成登录确认。
//   - bind_phone/real_name/account_risk：提示去酷狗客户端完成后重试。
//   - 其余：诚实显示暂不支持。
//
// 「已完成，重试」重新提交原登录（密码或验证码）；验证回执成功只代表服务端
// 确认，不等于登录成功。取消/关闭登录/切换登录方式都会撤销浏览器会话并清空
// 事件；浏览器 180 秒超时回到可重试的错误态。

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/apierr"
	"probe/domain"
)

type loginVerifyState int

const (
	verifyIdle loginVerifyState = iota
	verifyLoading
	verifyReady
	verifyWaiting
	verifyVerifying
	verifyVerified
	verifyError
)

type loginVerifyOrigin int

const (
	verifyFromPassword loginVerifyOrigin = iota
	verifyFromSMS
)

type loginVerifyMode int

const (
	verifyModeUnsupported loginVerifyMode = iota
	verifyModeTencent
	verifyModeSMS
	verifyModeLogin
	verifyModeExternal
)

var tencentVerificationAppID = regexp.MustCompile(`^[0-9]{1,20}$`)

// challengeEventID 提取登录错误里的 SSA 事件 id；非 challenge 返回 false。
func challengeEventID(err error) (string, bool) {
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindChallenge || apiErr.Challenge == nil {
		return "", false
	}
	eventID := strings.TrimSpace(apiErr.Challenge.EventID)
	if eventID == "" {
		return "", false
	}
	return eventID, true
}

// beginSSAVerification 打开验证浮层并异步拉取 get_verify_info 配置。
func (s *Shell) beginSSAVerification(eventID string) {
	if eventID == "" {
		return
	}
	s.closeVerification()
	s.verifyGen++
	gen := s.verifyGen
	s.verifyOpen = true
	s.verifyState = verifyLoading
	s.verifyEventID = eventID
	s.verifyInfo = nil
	s.verifyError = ""
	s.verifySMS = ""
	if s.loginMethod == methodSMS {
		s.verifyOrigin = verifyFromSMS
		s.verifySMSUser = s.smsPendingUser
	} else {
		s.verifyOrigin = verifyFromPassword
		s.verifySMSUser = 0
	}
	info := s.deps.LoginVerification.Info
	if info == nil {
		s.verifyState = verifyError
		s.verifyError = "未接入安全验证服务，无法完成验证"
		return
	}
	go func() {
		configuration, err := info(context.Background(), eventID)
		s.update(func() {
			if gen != s.verifyGen || !s.verifyOpen {
				return
			}
			if err != nil {
				log.Printf("ui: 获取安全验证信息失败: %v", err)
				s.verifyState = verifyError
				s.verifyError = verificationInfoReason(err)
				return
			}
			if configuration == nil {
				s.verifyState = verifyError
				s.verifyError = "安全验证服务未返回配置"
				return
			}
			s.verifyInfo = configuration
			if reason := verificationConfigError(configuration); reason != "" {
				s.verifyState = verifyError
				s.verifyError = reason
				return
			}
			s.verifyState = verifyReady
		})
	}()
}

// verificationInfoReason 把 get_verify_info 的失败换成界面可读文案；
// 未登录/挑战失效分别给明确下一步，不输出 URL 或凭证。
func verificationInfoReason(err error) string {
	var apiErr *apierr.ApiError
	if errors.As(err, &apiErr) {
		switch apiErr.Kind {
		case apierr.KindAuthentication:
			return "需要先登录账号后再验证，请完成登录后重试"
		case apierr.KindChallenge:
			return "安全验证信息已失效，请重新登录后再试"
		}
	}
	return "无法获取安全验证信息：" + briefReason(err)
}

// verificationConfigError 对齐上游 VerificationService：腾讯验证码要求
// v_type=23 且 AppId 为 1–20 位十进制；其余配置不合法时给可重试错误。
func verificationConfigError(info *domain.VerificationConfiguration) string {
	if info == nil {
		return "安全验证服务未返回配置"
	}
	if info.Provider == "tencent" &&
		(info.VerificationType != 23 || !tencentVerificationAppID.MatchString(info.AppID)) {
		return "验证码配置无效，请重试"
	}
	return ""
}

// verificationProviderName 对齐上游 providerName 的中文名。
func verificationProviderName(info *domain.VerificationConfiguration) string {
	if info == nil {
		return "未知验证"
	}
	switch info.Provider {
	case "sms":
		return "手机验证码"
	case "login":
		return "登录确认"
	case "bind_phone":
		return "绑定手机号"
	case "real_name":
		return "实名认证"
	case "account_risk":
		return "账号风控"
	}
	switch info.Vendor {
	case "GT":
		return "极验验证码"
	case "KG":
		return "酷狗滑块"
	case "KG2":
		return "酷狗旋转"
	case "SM":
		return "数美验证码"
	case "YD":
		return "网易易盾"
	}
	if info.Provider == "tencent" {
		return "腾讯验证码"
	}
	return "未知验证"
}

// verificationPresentation 生成浮层标题/说明与交互模式。
func verificationPresentation(info *domain.VerificationConfiguration) (string, string, loginVerifyMode) {
	if info == nil {
		return "安全验证", "正在准备验证信息…", verifyModeUnsupported
	}
	display := strings.TrimSpace(info.DisplayMessage)
	switch info.Provider {
	case "sms":
		if display == "" {
			display = "请输入酷狗下发的验证码。"
		}
		return "短信安全验证", display, verifyModeSMS
	case "login":
		if display == "" {
			display = "请先在酷狗客户端完成登录确认，然后点「已完成，重试」。"
		}
		return "登录确认", display, verifyModeLogin
	case "bind_phone":
		if display == "" {
			display = "当前账号需绑定手机号后才能继续操作。请前往酷狗客户端完成绑定后点「已完成，重试」。"
		}
		return "需要绑定手机号", display, verifyModeExternal
	case "real_name":
		if display == "" {
			display = "当前账号需要完成实名认证。请前往酷狗客户端完成认证后点「已完成，重试」。"
		}
		return "需要实名认证", display, verifyModeExternal
	case "account_risk":
		if display == "" {
			display = "当前账号被酷狗风控限制。请在酷狗客户端完成申诉后点「已完成，重试」。"
		}
		return "账号被风控", display, verifyModeExternal
	case "tencent":
		note := "将在系统浏览器中打开本机验证页面；完成后回到此处点「已完成，重试」。"
		if display != "" {
			display += "\n" + note
		} else {
			display = note
		}
		return verificationProviderName(info), display, verifyModeTencent
	default:
		return "安全验证", fmt.Sprintf(
			"当前需要%s（v_type=%d），暂不支持自动处理。可前往酷狗客户端完成后点「已完成，重试」。",
			verificationProviderName(info), info.VerificationType), verifyModeUnsupported
	}
}

// openVerificationPage 启动本机回环验证页并交给系统浏览器；再次点击会撤销
// 旧页面（旧 capability 立即失效）并生成新页面。
func (s *Shell) openVerificationPage() {
	if !s.verifyOpen || s.verifyInfo == nil || s.verifyInfo.Provider != "tencent" {
		return
	}
	if s.verifyState == verifyLoading || s.verifyState == verifyVerifying {
		return
	}
	if reason := verificationConfigError(s.verifyInfo); reason != "" {
		s.verifyState = verifyError
		s.verifyError = reason
		return
	}
	browser := s.deps.LoginVerification.Browser
	if browser == nil {
		s.verifyState = verifyError
		s.verifyError = "未接入浏览器验证服务，无法打开验证页面"
		return
	}
	if s.verifyCancel != nil {
		s.verifyCancel()
		s.verifyCancel = nil
	}
	s.verifyRun++
	run := s.verifyRun
	ctx, cancel := context.WithCancel(context.Background())
	s.verifyCancel = cancel
	gen := s.verifyGen
	eventID, appID := s.verifyEventID, s.verifyInfo.AppID
	s.verifyState = verifyWaiting
	s.verifyError = ""
	open := s.deps.LoginVerification.OpenBrowser
	go func() {
		err := browser(ctx, eventID, appID, func(url string) error {
			if open == nil {
				return errors.New("未接入系统浏览器打开器")
			}
			return open(url)
		})
		s.update(func() {
			// 每次打开浏览器有独立 run id：旧页面晚到的回调不能清掉新页面的
			// cancel，也不能改写新页面的状态（B2）。
			if run != s.verifyRun {
				return
			}
			s.verifyCancel = nil
			if gen != s.verifyGen || !s.verifyOpen {
				return
			}
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				log.Printf("ui: 浏览器验证失败: %v", err)
				s.verifyState = verifyError
				if errors.Is(err, context.DeadlineExceeded) {
					s.verifyError = "浏览器验证已超时，请重新开始"
				} else {
					s.verifyError = briefReason(err)
				}
				return
			}
			s.verifyState = verifyVerified
		})
	}()
}

// submitVerificationSMS 提交短信验证码回执（verify_type=32）。
func (s *Shell) submitVerificationSMS() {
	if !s.verifyOpen || s.verifyInfo == nil || s.verifyInfo.Provider != "sms" {
		return
	}
	if s.verifyState == verifyLoading || s.verifyState == verifyVerifying {
		return
	}
	code := strings.TrimSpace(s.verifySMS)
	if code == "" {
		s.verifyError = "请输入短信验证码"
		s.verifyState = verifyError
		return
	}
	if len(code) > 128 {
		s.verifyError = "短信验证码过长"
		s.verifyState = verifyError
		return
	}
	submit := s.deps.LoginVerification.Submit
	if submit == nil {
		s.verifyState = verifyError
		s.verifyError = "未接入安全验证提交服务"
		return
	}
	gen := s.verifyGen
	eventID := s.verifyEventID
	verifyType := s.verifyInfo.VerificationType
	s.verifyState = verifyVerifying
	s.verifyError = ""
	go func() {
		err := submit(context.Background(), eventID, verifyType, code)
		s.update(func() {
			if gen != s.verifyGen || !s.verifyOpen {
				return
			}
			if err != nil {
				log.Printf("ui: 提交短信安全验证失败: %v", err)
				s.verifyState = verifyError
				var apiErr *apierr.ApiError
				if errors.As(err, &apiErr) && apiErr.Code != nil && *apiErr.Code == 30791 {
					s.verifyError = "验证未通过，请重新完成图形验证"
				} else {
					s.verifyError = "安全验证失败：" + briefReason(err)
				}
				return
			}
			s.verifyState = verifyVerified
		})
	}()
}

// retryVerificationLogin 关闭验证浮层并重新提交原登录。验证是否通过由登录
// 端点自己判断；这里不把验证回执当作登录成功。
func (s *Shell) retryVerificationLogin() {
	if !s.verifyOpen || s.verifyState == verifyLoading || s.verifyState == verifyVerifying {
		return
	}
	origin := s.verifyOrigin
	userID := s.verifySMSUser
	s.closeVerification()
	switch origin {
	case verifyFromSMS:
		if userID != 0 {
			s.submitSMSLogin(&userID)
		} else {
			s.submitSMSLogin(nil)
		}
	default:
		s.submitPasswordLogin()
	}
}

// closeVerification 撤销浏览器会话并清空验证浮层。
func (s *Shell) closeVerification() {
	s.verifyGen++
	s.verifyRun++
	if s.verifyCancel != nil {
		s.verifyCancel()
		s.verifyCancel = nil
	}
	s.verifyOpen = false
	s.verifyState = verifyIdle
	s.verifyEventID = ""
	s.verifyInfo = nil
	s.verifyError = ""
	s.verifySMS = ""
	s.verifySMSUser = 0
}

// loginVerifyOverlay 画 SSA 验证浮层；覆盖在登录遮罩之上并吞掉点击。
func (s *Shell) loginVerifyOverlay(c *ui.Context) {
	if !s.verifyOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	title, description, mode := verificationPresentation(s.verifyInfo)
	if s.verifyInfo == nil && s.verifyState == verifyError {
		description = "无法获取安全验证配置，请重新获取。"
	}
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.45)).
			OnClick(func() {}) // 验证期间不允许点遮罩关闭
		const cardW float32 = 420
		cardH := float32(360)
		if mode == verifyModeSMS {
			cardH = 420
		}
		x := (w - cardW) / 2
		if x < 8 {
			x = 8
		}
		y := (h - cardH) / 2
		if y < 16 {
			y = 16
		}
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(cardW).
			Padding(22).Gap(10)
		s.dialogPane(panel, DialogRadius, false).Children(func() {
			ui.Text(c, title).FontSize(20).FontWeight(700)
			ui.Text(c, description).FontSize(13.5).TextColor(t.TextMuted).Wrap()
			if s.verifyInfo != nil {
				ui.Text(c, fmt.Sprintf("验证方式：%s · v_type=%d",
					verificationProviderName(s.verifyInfo), s.verifyInfo.VerificationType)).
					FontSize(12).TextColor(t.TextMuted)
			}
			switch s.verifyState {
			case verifyLoading:
				ui.Text(c, "正在获取安全验证信息…").FontSize(13).TextColor(t.TextMuted)
			case verifyWaiting:
				ui.Text(c, "浏览器验证进行中，请完成验证后返回此处。").
					FontSize(CaptionSize).TextColor(t.TextMuted).Wrap()
			case verifyVerified:
				ui.Text(c, "验证已提交，请点「已完成，重试」继续登录。").
					FontSize(CaptionSize).TextColor(t.Accent).Wrap()
			}
			if s.verifyState == verifyError && s.verifyError != "" {
				ui.Text(c, s.verifyError).FontSize(CaptionSize).TextColor(t.Danger).Wrap()
			}
			if mode == verifyModeSMS && s.verifyState != verifyLoading && s.verifyState != verifyVerified {
				input := ui.TextInput(c, &s.verifySMS).Placeholder("短信验证码").
					Label("验证码").Width(320)
				if input.Submitted() {
					s.submitVerificationSMS()
				}
			}
			ui.Spacer(c).Grow(1)
			if mode == verifyModeSMS && s.verifyState != verifyVerified {
				label := "提交验证"
				if s.verifyState == verifyVerifying {
					label = "正在验证…"
				}
				if primaryButton(c, label).
					Disabled(s.verifyState == verifyVerifying || strings.TrimSpace(s.verifySMS) == "").
					Clicked() {
					s.submitVerificationSMS()
				}
			}
			if mode == verifyModeTencent && s.verifyState != verifyLoading &&
				s.verifyState != verifyVerifying && verificationConfigError(s.verifyInfo) == "" {
				label := "打开验证页面"
				if s.verifyState == verifyWaiting {
					label = "重新打开验证页面"
				}
				if primaryButton(c, label).Clicked() {
					s.openVerificationPage()
				}
			}
			if s.verifyInfo == nil || (s.verifyState == verifyError && verificationConfigError(s.verifyInfo) != "") {
				if primaryButton(c, "重新获取验证信息").Clicked() {
					s.beginSSAVerification(s.verifyEventID)
				}
			}
			if mode == verifyModeLogin {
				if pillButton(c, nil, "改用扫码登录", t.SurfaceHover, t.Text).Clicked() {
					s.closeVerification()
					s.switchLoginMethod(methodKugou)
				}
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if pillButton(c, nil, "取消", t.SurfaceHover, t.Text).Clicked() {
					s.closeVerification()
				}
				spacer := ui.Spacer(c).Grow(1)
				_ = spacer
				retry := pillButton(c, nil, "已完成，重试", t.SurfaceHover, t.Text)
				if s.verifyState != verifyLoading && s.verifyState != verifyVerifying {
					retry = primaryButton(c, "已完成，重试")
				} else {
					retry = retry.Disabled(true)
				}
				if retry.Clicked() {
					s.retryVerificationLogin()
				}
			})
		})
	})
}
