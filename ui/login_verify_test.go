package ui

// SSA 验证浮层状态机测试：challenge → get_verify_info → 重试原登录。
// 只使用生成的控制输入，不包含任何真实验证码。

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/apierr"
	"probe/domain"
)

func challengeError(eventID string) error {
	return &apierr.ApiError{
		Kind:      apierr.KindChallenge,
		Challenge: &apierr.Challenge{EventID: eventID},
		Message:   "需要完成账号安全验证",
	}
}

func TestPasswordLoginChallengeOpensVerificationAndRetries(t *testing.T) {
	updates := make(chan func(), 16)
	loginCalls := 0
	var infoEvent string
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			PasswordLogin: func(context.Context, string, string) (*domain.LoginAuthorization, error) {
				loginCalls++
				if loginCalls == 1 {
					return nil, challengeError("evt-pass-1")
				}
				return &domain.LoginAuthorization{UserID: 7, Token: "tok", Nickname: "小明"}, nil
			},
		},
		LoginVerification: LoginVerificationDeps{
			Info: func(_ context.Context, eventID string) (*domain.VerificationConfiguration, error) {
				infoEvent = eventID
				return &domain.VerificationConfiguration{
					Provider: "tencent", Vendor: "TX", AppID: "197787253",
					VerificationType: 23, DisplayMessage: "请完成安全验证",
				}, nil
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodPassword
	s.loginMethodIndex = methodPassword
	s.loginUser = "user"
	s.loginPassword = "pw"
	s.submitPasswordLogin()
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyReady })
	if !s.verifyOpen || infoEvent != "evt-pass-1" {
		t.Fatalf("验证浮层未就绪: open=%v event=%q state=%v", s.verifyOpen, infoEvent, s.verifyState)
	}
	if s.loginBusy || s.loginPassword != "pw" {
		t.Fatalf("挑战后应保留表单供重试: busy=%v pwd=%q", s.loginBusy, s.loginPassword)
	}
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, label := range []string{"腾讯验证码", "请完成安全验证", "打开验证页面", "已完成，重试", "取消"} {
		if !tt.HasText(label) {
			t.Fatalf("验证浮层缺少 %q", label)
		}
	}
	s.retryVerificationLogin()
	pumpUpdates(t, updates, func() bool { return s.loggedIn })
	if loginCalls != 2 || s.verifyOpen || s.nickname != "小明" {
		t.Fatalf("重试结果不符: calls=%d open=%v nick=%q", loginCalls, s.verifyOpen, s.nickname)
	}
}

func TestSMSChallengeSubmitThenRetryLogin(t *testing.T) {
	updates := make(chan func(), 16)
	loginCalls := 0
	var submittedType uint32
	var submittedProof string
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			SMSLogin: func(context.Context, string, string, *uint64) (*LoginSMSResult, error) {
				loginCalls++
				if loginCalls == 1 {
					return nil, challengeError("evt-sms-1")
				}
				return &LoginSMSResult{UserID: 11, Token: "tok", Nickname: "小红"}, nil
			},
		},
		LoginVerification: LoginVerificationDeps{
			Info: func(context.Context, string) (*domain.VerificationConfiguration, error) {
				return &domain.VerificationConfiguration{
					Provider: "sms", VerificationType: 32, DisplayMessage: "请输入酷狗下发的验证码",
				}, nil
			},
			Submit: func(_ context.Context, eventID string, verifyType uint32, proof string) error {
				if eventID != "evt-sms-1" {
					t.Errorf("事件 id=%q", eventID)
				}
				submittedType, submittedProof = verifyType, proof
				return nil
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodSMS
	s.loginMethodIndex = methodSMS
	s.smsMobile = "13800138000"
	s.smsCode = "123456"
	s.submitSMSLogin(nil)
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyReady })
	if !s.verifyOpen || s.verifyOrigin != verifyFromSMS {
		t.Fatalf("短信挑战状态不符: open=%v origin=%v", s.verifyOpen, s.verifyOrigin)
	}
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, label := range []string{"短信安全验证", "验证码", "提交验证", "已完成，重试"} {
		if !tt.HasText(label) {
			t.Fatalf("短信验证浮层缺少 %q", label)
		}
	}
	s.verifySMS = "654321"
	s.submitVerificationSMS()
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyVerified })
	if submittedType != 32 || submittedProof != "654321" {
		t.Fatalf("提交参数=%d/%q", submittedType, submittedProof)
	}
	s.retryVerificationLogin()
	pumpUpdates(t, updates, func() bool { return s.loggedIn })
	if loginCalls != 2 || s.nickname != "小红" {
		t.Fatalf("短信重试登录失败: calls=%d nick=%q", loginCalls, s.nickname)
	}
}

func TestVerificationLoadingReadyAndCancelStates(t *testing.T) {
	updates := make(chan func(), 16)
	release := make(chan struct{})
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			PasswordLogin: func(context.Context, string, string) (*domain.LoginAuthorization, error) {
				return nil, challengeError("evt-loading")
			},
		},
		LoginVerification: LoginVerificationDeps{
			Info: func(context.Context, string) (*domain.VerificationConfiguration, error) {
				<-release
				return &domain.VerificationConfiguration{
					Provider: "sms", VerificationType: 32,
				}, nil
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodPassword
	s.loginUser = "user"
	s.loginPassword = "pw"
	s.submitPasswordLogin()
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyLoading })
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("正在获取安全验证信息…") {
		t.Fatal("加载态应显示获取配置提示")
	}
	close(release)
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyReady })
	if !s.verifyOpen || s.verifyInfo == nil || s.verifyInfo.Provider != "sms" {
		t.Fatalf("就绪态不符: %+v", s.verifyInfo)
	}
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if s.verifyOpen || s.verifyState != verifyIdle {
		t.Fatalf("取消后应清空验证浮层: open=%v state=%v", s.verifyOpen, s.verifyState)
	}
}

func TestVerificationInfoFailureShowsErrorAndResets(t *testing.T) {
	updates := make(chan func(), 16)
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			PasswordLogin: func(context.Context, string, string) (*domain.LoginAuthorization, error) {
				return nil, challengeError("evt-fail")
			},
		},
		LoginVerification: LoginVerificationDeps{
			Info: func(context.Context, string) (*domain.VerificationConfiguration, error) {
				return nil, errors.New("网络断开")
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodPassword
	s.loginUser = "user"
	s.loginPassword = "pw"
	s.submitPasswordLogin()
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyError })
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("无法获取安全验证信息：网络断开") {
		t.Fatal("错误态应显示固定原因")
	}
	if !tt.HasText("重新获取验证信息") {
		t.Fatal("错误态应允许重新获取配置")
	}
	s.closeLogin()
	if s.verifyOpen || s.verifyInfo != nil || s.verifyState != verifyIdle {
		t.Fatalf("关闭登录应清空验证态: open=%v info=%v state=%v",
			s.verifyOpen, s.verifyInfo, s.verifyState)
	}
}

func TestVerificationPresentationAndAuthReason(t *testing.T) {
	if got := verificationInfoReason(apierr.Authentication(20018)); !strings.Contains(got, "需要先登录账号") {
		t.Fatalf("未登录原因=%q", got)
	}
	cases := []struct {
		info  domain.VerificationConfiguration
		title string
		mode  loginVerifyMode
	}{
		{domain.VerificationConfiguration{Provider: "sms", VerificationType: 32}, "短信安全验证", verifyModeSMS},
		{domain.VerificationConfiguration{Provider: "login", VerificationType: 38}, "登录确认", verifyModeLogin},
		{domain.VerificationConfiguration{Provider: "bind_phone", VerificationType: 36}, "需要绑定手机号", verifyModeExternal},
		{domain.VerificationConfiguration{Provider: "real_name", VerificationType: 34}, "需要实名认证", verifyModeExternal},
		{domain.VerificationConfiguration{Provider: "account_risk", VerificationType: 51}, "账号被风控", verifyModeExternal},
		{domain.VerificationConfiguration{Provider: "tencent", Vendor: "TX", VerificationType: 23}, "腾讯验证码", verifyModeTencent},
		{domain.VerificationConfiguration{Provider: "unsupported", VerificationType: 99}, "安全验证", verifyModeUnsupported},
	}
	for _, tc := range cases {
		title, desc, mode := verificationPresentation(&tc.info)
		if title != tc.title || mode != tc.mode || desc == "" {
			t.Errorf("provider=%s -> %q/%v/%q", tc.info.Provider, title, mode, desc)
		}
	}
}

func TestVerificationPageReopenUsesIndependentRun(t *testing.T) {
	updates := make(chan func(), 16)
	type browserRun struct {
		ctx     context.Context
		release chan struct{}
		result  error
	}
	runs := make(chan *browserRun, 4)
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			PasswordLogin: func(context.Context, string, string) (*domain.LoginAuthorization, error) {
				return nil, challengeError("evt-reopen")
			},
		},
		LoginVerification: LoginVerificationDeps{
			Info: func(context.Context, string) (*domain.VerificationConfiguration, error) {
				return &domain.VerificationConfiguration{
					Provider: "tencent", Vendor: "TX", AppID: "197787253", VerificationType: 23,
				}, nil
			},
			Browser: func(ctx context.Context, _ string, _ string, _ func(string) error) error {
				r := &browserRun{ctx: ctx, release: make(chan struct{})}
				runs <- r
				<-r.release
				return r.result
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodPassword
	s.loginUser = "user"
	s.loginPassword = "pw"
	s.submitPasswordLogin()
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyReady })

	s.openVerificationPage()
	var first *browserRun
	select {
	case first = <-runs:
	case <-time.After(2 * time.Second):
		t.Fatal("第一次打开验证页未启动")
	}
	s.openVerificationPage()
	var second *browserRun
	select {
	case second = <-runs:
	case <-time.After(2 * time.Second):
		t.Fatal("第二次打开验证页未启动")
	}
	select {
	case <-first.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("重新打开时应取消旧浏览器会话")
	}

	// 旧会话忽略取消并晚到成功；它的回调不能改写新会话状态或清空新 cancel。
	first.result = nil
	close(first.release)
	select {
	case fn := <-updates:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("旧浏览器回调未投递")
	}
	if s.verifyState != verifyWaiting {
		t.Fatalf("旧回调不应改写新状态，实际 %v", s.verifyState)
	}
	if s.verifyCancel == nil {
		t.Fatal("旧回调不应清空新会话的 cancel")
	}
	select {
	case <-second.ctx.Done():
		t.Fatal("旧回调不应取消新浏览器会话")
	default:
	}

	// 关闭验证浮层必须能撤销第二次打开的会话。
	s.closeVerification()
	select {
	case <-second.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("关闭验证浮层未取消新浏览器会话")
	}
	if s.verifyCancel != nil {
		t.Fatal("关闭后 verifyCancel 应为空")
	}
	close(second.release)
}

func TestVerificationBrowserTimeoutState(t *testing.T) {
	updates := make(chan func(), 16)
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			PasswordLogin: func(context.Context, string, string) (*domain.LoginAuthorization, error) {
				return nil, challengeError("evt-timeout")
			},
		},
		LoginVerification: LoginVerificationDeps{
			Info: func(context.Context, string) (*domain.VerificationConfiguration, error) {
				return &domain.VerificationConfiguration{
					Provider: "tencent", Vendor: "TX", AppID: "197787253", VerificationType: 23,
				}, nil
			},
			Browser: func(context.Context, string, string, func(string) error) error {
				return errors.New("浏览器验证已超时，请重新开始")
			},
			OpenBrowser: func(string) error { return nil },
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodPassword
	s.loginUser = "user"
	s.loginPassword = "pw"
	s.submitPasswordLogin()
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyReady })
	s.openVerificationPage()
	pumpUpdates(t, updates, func() bool { return s.verifyState == verifyError })
	if !strings.Contains(s.verifyError, "超时") {
		t.Fatalf("超时错误=%q", s.verifyError)
	}
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("浏览器验证已超时，请重新开始") {
		t.Fatal("界面应显示超时原因")
	}
	if !tt.HasText("打开验证页面") {
		t.Fatal("超时后应允许重新打开验证页面")
	}
}
