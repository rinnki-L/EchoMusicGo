package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/api/login_qq_qr_create"
	"probe/api/login_wx_create"
	"probe/domain"
)

// 登录成功前已打开发现页时，reset 清掉 discoveryStarted 后仍要重拉发现数据。
func TestApplyAuthorizedLoginReloadsDiscoveryAfterReset(t *testing.T) {
	up := newUpdates()
	called := make(chan struct{}, 1)
	s := newTestShell(ShellDeps{
		Update: up.send,
		DailyRecommend: func(context.Context) ([]domain.SearchSong, error) {
			select {
			case called <- struct{}{}:
			default:
			}
			return nil, nil
		},
	})
	s.discoveryStarted = true
	s.applyAuthorizedLogin(&domain.QrAuthorization{Nickname: "用户"})
	if !s.discoveryStarted {
		t.Fatal("登录成功后发现页应保持已启动状态")
	}
	up.flush(t, 1)
	select {
	case <-called:
	default:
		t.Fatal("登录成功后应重拉每日推荐")
	}
}

func TestLoginOverlayShowsMethodSwitch(t *testing.T) {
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
	}
	// 二维码占位块应居中：960 宽时卡片中心是 480。
	r, ok := tt.Find("二维码准备中…")
	if !ok {
		t.Fatal("找不到二维码占位块")
	}
	if center := r.X + r.W/2; npAbs32(center-480) > 1 {
		t.Fatalf("二维码没有居中：center=%.1f，want 480", center)
	}
}

func TestSwitchToQQUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.switchLoginMethod(methodQQ)
	if s.loginMethod != methodQQ || s.loginMethodIndex != methodQQ {
		t.Fatalf("方式未切换: method=%d idx=%d", s.loginMethod, s.loginMethodIndex)
	}
	if s.login != loginUnavailable || !strings.Contains(s.loginStatus, "QQ") {
		t.Fatalf("缺依赖应 unavailable: state=%v status=%q", s.login, s.loginStatus)
	}
}

func TestQQCreateFlow(t *testing.T) {
	updates := make(chan func(), 16)
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			QQCreate: func(context.Context) (*login_qq_qr_create.Created, error) {
				return &login_qq_qr_create.Created{
					Session:      login_qq_qr_create.Session{XLoginURL: "u", PtLoginSig: "s", Qrsig: "q", Cookie: "c", OpenloginData: "d"},
					ImageDataURL: "data:image/png;base64,AAAA",
				}, nil
			},
			QQPoll: func(context.Context, login_qq_qr_create.Session) (*domain.QrLoginStatus, error) {
				return &domain.QrLoginStatus{State: domain.QrStateWaiting}, nil
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.switchLoginMethod(methodQQ)
	pumpUpdates(t, updates, func() bool { return s.login == loginWaiting && s.qqLogin.has })
	if s.loginMethod != methodQQ || s.qqLogin.session.Qrsig != "q" {
		t.Fatalf("QQ 会话未建立: %+v", s.qqLogin)
	}
}

func TestWXCreateFlow(t *testing.T) {
	updates := make(chan func(), 16)
	s := newTestShell(ShellDeps{
		LoginMethods: LoginMethodDeps{
			WXCreate: func(context.Context) (*login_wx_create.Session, error) {
				return &login_wx_create.Session{Key: "uuid-1", ImageDataURL: "data:image/jpeg;base64,AAAA"}, nil
			},
			WXPoll: func(context.Context, string) (*domain.QrLoginStatus, error) {
				return &domain.QrLoginStatus{State: domain.QrStateWaiting}, nil
			},
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loginOpen = true
	s.switchLoginMethod(methodWX)
	pumpUpdates(t, updates, func() bool { return s.login == loginWaiting && s.wxKey == "uuid-1" })
	if s.loginMethod != methodWX {
		t.Fatalf("方式=%d", s.loginMethod)
	}
}

func TestApplyMethodPollAuthorized(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.loginMethod = methodWX
	s.loginGen = 3
	s.applyMethodPoll(3, methodWX, &domain.QrLoginStatus{
		State:         domain.QrStateAuthorized,
		Authorization: &domain.QrAuthorization{UserID: 1, Token: "t", Nickname: "小明", AvatarURL: "http://a"},
	}, nil)
	if !s.loggedIn || s.nickname != "小明" || s.login != loginAuthorized {
		t.Fatalf("授权后状态不符: loggedIn=%v nick=%q login=%v", s.loggedIn, s.nickname, s.login)
	}
}

func TestApplyMethodPollScannedAndMismatch(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.loginMethod = methodQQ
	s.loginGen = 5
	// 方式不匹配的迟到结果应被丢弃。
	s.applyMethodPoll(5, methodWX, &domain.QrLoginStatus{State: domain.QrStateAuthorized}, nil)
	if s.loggedIn {
		t.Fatal("方式不匹配的结果不应生效")
	}
	s.applyMethodPoll(5, methodQQ, &domain.QrLoginStatus{State: domain.QrStateScanned}, nil)
	if s.login != loginScanned {
		t.Fatalf("scanned 应置 loginScanned: %v", s.login)
	}
}
