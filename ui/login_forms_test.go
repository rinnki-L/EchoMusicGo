package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func TestLoginOverlayShowsFiveMethods(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.login = loginWaiting
	s.loginStatus = "等待扫码…"
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, label := range []string{"扫码", "QQ", "微信", "密码", "验证"} {
		if !tt.HasText(label) {
			t.Fatalf("登录遮罩应显示方式切换项 %q", label)
		}
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("找不到方式切换项 %q", label)
		}
		// 卡片 360 宽居中于 960：内容区 x∈[320,640]；五段不能横向溢出。
		if r.X < 319 || r.X+r.W > 641 {
			t.Fatalf("方式切换项 %q 超出卡片内容区: x=%.1f w=%.1f", label, r.X, r.W)
		}
	}
}

func TestPasswordLoginFormRender(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.switchLoginMethod(methodPassword)
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, label := range []string{"账号登录", "可能需要安全验证", "用户名", "密码", "立即登录"} {
		if !tt.HasText(label) {
			t.Fatalf("密码登录表单缺少 %q", label)
		}
	}
}

func TestSMSLoginFormRender(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.switchLoginMethod(methodSMS)
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, label := range []string{"验证码登录", "无需密码，快捷安全", "手机号码", "验证码", "获取验证码", "立即登录"} {
		if !tt.HasText(label) {
			t.Fatalf("验证码登录表单缺少 %q", label)
		}
	}
}

func TestPasswordLoginFlow(t *testing.T) {
	updates := make(chan func(), 16)
	var gotUser, gotPass string
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			PasswordLogin: func(_ context.Context, username, password string) (*domain.LoginAuthorization, error) {
				gotUser, gotPass = username, password
				return &domain.LoginAuthorization{UserID: 7, Token: "tok", Nickname: "小明", AvatarURL: "http://a"}, nil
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
	pumpUpdates(t, updates, func() bool { return s.loggedIn })
	if gotUser != "user" || gotPass != "pw" {
		t.Fatalf("登录参数不符: %q %q", gotUser, gotPass)
	}
	if s.nickname != "小明" || s.login != loginAuthorized || s.loginBusy || s.loginPassword != "" {
		t.Fatalf("登录成功后状态不符: %+v", s.login)
	}
}

func TestPasswordLoginValidation(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.loginMethod = methodPassword
	s.loginUser = ""
	s.loginPassword = ""
	s.submitPasswordLogin()
	if !strings.Contains(s.loginError, "用户名和密码") {
		t.Fatalf("空表单应提示: %q", s.loginError)
	}
	s.loginUser = "u"
	s.loginPassword = "p"
	s.submitPasswordLogin()
	if !strings.Contains(s.loginError, "未接入") {
		t.Fatalf("缺依赖应提示未接入: %q", s.loginError)
	}
}

func TestSendSMSCodeCountdown(t *testing.T) {
	updates := make(chan func(), 16)
	gotMobile := ""
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			SendSMSCode: func(_ context.Context, mobile string) error {
				gotMobile = mobile
				return nil
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodSMS
	s.loginMethodIndex = methodSMS
	s.smsMobile = "13800138000"
	s.sendSMSCode()
	pumpUpdates(t, updates, func() bool { return s.smsCountdown == 60 })
	if gotMobile != "13800138000" || s.smsSending {
		t.Fatalf("发码状态不符: mobile=%q sending=%v", gotMobile, s.smsSending)
	}
	ticker := s.smsCountdownStop
	if ticker == nil {
		t.Fatal("倒计时应启动")
	}
	s.closeLogin()
	if s.smsCountdownStop != nil {
		t.Fatal("关闭登录应停止倒计时")
	}
}

func TestSMSLoginCandidatesThenSelect(t *testing.T) {
	updates := make(chan func(), 16)
	calls := 0
	var gotUserID *uint64
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			SMSLogin: func(_ context.Context, mobile, code string, userID *uint64) (*LoginSMSResult, error) {
				calls++
				if mobile != "13800138000" || code != "123456" {
					t.Errorf("参数不符: %q %q", mobile, code)
				}
				gotUserID = userID
				if calls == 1 {
					return &LoginSMSResult{Candidates: []LoginSMSCandidate{
						{UserID: 11, Nickname: "小明", Username: "ming"},
						{UserID: 12, Nickname: "小红"},
					}}, nil
				}
				return &LoginSMSResult{UserID: 11, Token: "tok", Nickname: "小明"}, nil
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
	pumpUpdates(t, updates, func() bool { return len(s.smsCandidates) == 2 })
	if s.smsError != "" || s.smsBusy {
		t.Fatalf("候选态不符: err=%q busy=%v", s.smsError, s.smsBusy)
	}
	if gotUserID != nil {
		t.Fatal("首轮不应带 userID")
	}
	s.selectSMSAccount(0)
	pumpUpdates(t, updates, func() bool { return s.loggedIn })
	if calls != 2 || gotUserID == nil || *gotUserID != 11 {
		t.Fatalf("第二轮应带选定 userID=11: calls=%d userID=%v", calls, gotUserID)
	}
	if s.nickname != "小明" || s.login != loginAuthorized {
		t.Fatalf("选定账号登录失败: nick=%q state=%v", s.nickname, s.login)
	}
}

func TestSMSLoginValidation(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.loginMethod = methodSMS
	s.smsMobile = "123"
	s.smsCode = ""
	s.submitSMSLogin(nil)
	if !strings.Contains(s.smsError, "手机号码和验证码") {
		t.Fatalf("校验提示不符: %q", s.smsError)
	}
}

func TestPasswordLoginErrorState(t *testing.T) {
	updates := make(chan func(), 16)
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			PasswordLogin: func(context.Context, string, string) (*domain.LoginAuthorization, error) {
				return nil, errors.New("账号或密码错误")
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodPassword
	s.loginMethodIndex = methodPassword
	s.loginUser = "user"
	s.loginPassword = "bad"
	s.submitPasswordLogin()
	pumpUpdates(t, updates, func() bool { return !s.loginBusy })
	if !strings.Contains(s.loginError, "登录失败") || s.loggedIn {
		t.Fatalf("错误态不符: err=%q loggedIn=%v", s.loginError, s.loggedIn)
	}
}

func TestSMSLoginLateSuccessAfterBackDropped(t *testing.T) {
	updates := make(chan func()) // 无缓冲：精确控制迟到回调的落地时机
	started := make(chan struct{})
	release := make(chan struct{})
	calls := 0
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			SMSLogin: func(_ context.Context, _, _ string, userID *uint64) (*LoginSMSResult, error) {
				calls++
				if calls == 1 {
					return &LoginSMSResult{Candidates: []LoginSMSCandidate{{UserID: 11, Nickname: "小明"}}}, nil
				}
				close(started)
				<-release
				return &LoginSMSResult{UserID: 11, Token: "tok", Nickname: "小明"}, nil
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
	pumpUpdates(t, updates, func() bool { return len(s.smsCandidates) == 1 })

	s.selectSMSAccount(0)
	<-started
	s.resetSMSCandidates() // 用户点「返回」重填
	close(release)
	select {
	case fn := <-updates:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("迟到回调未落地")
	}
	if s.loggedIn || s.login == loginAuthorized {
		t.Fatalf("返回后迟到的成功结果不应登录: loggedIn=%v state=%v", s.loggedIn, s.login)
	}
	if s.smsBusy {
		t.Fatal("返回后应复位 busy")
	}
}

func TestSMSLoginErrorState(t *testing.T) {
	updates := make(chan func(), 16)
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			SMSLogin: func(context.Context, string, string, *uint64) (*LoginSMSResult, error) {
				return nil, errors.New("验证码错误")
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.loginMethod = methodSMS
	s.loginMethodIndex = methodSMS
	s.smsMobile = "13800138000"
	s.smsCode = "000000"
	s.submitSMSLogin(nil)
	pumpUpdates(t, updates, func() bool { return !s.smsBusy })
	if !strings.Contains(s.smsError, "登录失败") || s.loggedIn {
		t.Fatalf("错误态不符: err=%q loggedIn=%v", s.smsError, s.loggedIn)
	}
}
