package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/apierr"
)

// 首次启动（未同意过协议）时弹出用户协议；点「同意并继续」写回标记并关闭。
func TestUserAgreementShownAndAccepted(t *testing.T) {
	saved := make(chan bool, 1)
	s := newTestShell(ShellDeps{
		LoadUserAgreement: func() (bool, error) { return false, nil },
		SaveUserAgreement: func(v bool) error { saved <- v; return nil },
	})
	if !s.agreementOpen {
		t.Fatal("未同意过协议时应打开协议对话框")
	}
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("用户条款") || !tt.HasText("同意并继续") {
		t.Fatalf("协议对话框未渲染：%v", tt.Texts())
	}
	if err := tt.Click("同意并继续"); err != nil {
		t.Fatalf("点击同意失败：%v", err)
	}
	tt.Frame()
	if s.agreementOpen {
		t.Fatal("同意后对话框应关闭")
	}
	if !s.agreementAccepted {
		t.Fatal("同意后 agreementAccepted 应为真")
	}
	select {
	case v := <-saved:
		if !v {
			t.Fatal("应持久化 accepted=true")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未调用 SaveUserAgreement")
	}
}

// 已同意过协议时启动不弹对话框。
func TestUserAgreementAcceptedSkipsDialog(t *testing.T) {
	s := newTestShell(ShellDeps{
		LoadUserAgreement: func() (bool, error) { return true, nil },
	})
	if s.agreementOpen {
		t.Fatal("已同意时不应弹协议对话框")
	}
}

// 开机自启动遇到首次协议遮罩必须保持主窗可见；同意后不再需要特别处理。
func TestStartupNeedsAttentionForAgreement(t *testing.T) {
	s := newTestShell(ShellDeps{
		LoadUserAgreement: func() (bool, error) { return false, nil },
	})
	if !s.StartupNeedsAttention() {
		t.Fatal("首次协议未处理时应要求启动可见")
	}
	s.acceptAgreement()
	if s.StartupNeedsAttention() {
		t.Fatal("协议已同意后不应再阻塞自启动隐藏")
	}
}

// 登录过期可能异步发生在自启动已隐藏主窗之后，必须请求把主窗显示回来；
// 重复错误只弹一次，不反复抢焦点。
func TestAuthExpiredShowsMainWindow(t *testing.T) {
	shown := 0
	s := newTestShell(ShellDeps{ShowMain: func() { shown++ }})
	s.loggedIn = true
	s.briefReason(apierr.New(apierr.KindAuthentication, "账号认证无效，请重新登录"))
	s.updateGate.frame()()
	if shown != 1 {
		t.Fatalf("登录过期应显示主窗一次，实际 %d", shown)
	}
	s.briefReason(apierr.New(apierr.KindAuthentication, "账号认证无效，请重新登录"))
	s.updateGate.frame()()
	if shown != 1 {
		t.Fatalf("重复错误不应重复显示主窗，实际 %d", shown)
	}
}

// 鉴权失效（已登录 + kind=authentication）经 briefReason 触发「登录已过期」。
func TestAuthExpiredDialogFromAuthError(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.briefReason(apierr.New(apierr.KindAuthentication, "账号认证无效，请重新登录"))
	if !s.authExpiredOpen {
		t.Fatal("已登录 + 鉴权失效应打开过期引导")
	}
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("登录已过期") || !tt.HasText("去登录") {
		t.Fatalf("过期引导未渲染：%v", tt.Texts())
	}
	if err := tt.Click("稍后再说"); err != nil {
		t.Fatalf("点击稍后再说失败：%v", err)
	}
	tt.Frame()
	if s.authExpiredOpen {
		t.Fatal("稍后再说后应关闭引导")
	}
	if !s.authExpiredDismissed {
		t.Fatal("稍后再说后应置抑制标记，避免反复弹窗")
	}
}

// 未登录时鉴权类错误不弹「登录已过期」（那是「请先登录」，不是过期）。
func TestAuthExpiredIgnoredWhenLoggedOut(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = false
	s.briefReason(apierr.New(apierr.KindAuthentication, "请先登录"))
	if s.authExpiredOpen {
		t.Fatal("未登录时不应弹出登录过期引导")
	}
}

// 非鉴权类错误不触发过期引导。
func TestAuthExpiredIgnoresNonAuthError(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.briefReason(apierr.New(apierr.KindTransport, "网络请求超时"))
	if s.authExpiredOpen {
		t.Fatal("非鉴权错误不应触发登录过期引导")
	}
}
