package ui

// B3：登录遮罩的登录方式切换（酷狗二维码 / QQ / 微信；W5 加密码 / 验证码）。
//
// 三种方式共用同一套 loginState 状态机与 loginQR 图片；差别只在「创建二维码 / 轮询状态」
// 依赖。所有网络都在 goroutine，结果经 update 回主线程；迟到结果按 loginGen、loginMethod
// 丢弃。凭证已由 services 落盘，界面只刷新账号态。

import (
	"context"
	"log"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/api/login_qq_qr_create"
	"probe/api/login_wx_create"
	"probe/domain"
)

const (
	methodKugou    = 0
	methodQQ       = 1
	methodWX       = 2
	methodPassword = 3
	methodSMS      = 4
)

// LoginSMSCandidate 是验证码登录 34175 的多账号候选（界面行，来自 api DTO 适配）。
type LoginSMSCandidate struct {
	UserID    uint64
	Nickname  string
	AvatarURL string
	Username  string
	AppID     *uint64
}

// LoginSMSResult 是 services.SMSLogin 的界面适配结果：授权成功时 UserID/Token
// 非空，多账号时 Candidates 非空。
type LoginSMSResult struct {
	UserID     uint64
	Token      string
	Nickname   string
	AvatarURL  string
	Candidates []LoginSMSCandidate
}

// qqLoginState 持有 QQ 二维码会话材料（不落日志）。has=false 表示尚无有效会话。
type qqLoginState struct {
	session login_qq_qr_create.Session
	has     bool
}

// LoginMethodDeps 是额外登录方式的编排适配面（services.LoginMethodsService 适配）。
// 全部为 nil 时，登录遮罩只保留酷狗二维码，并显示「未接入」。
type LoginMethodDeps struct {
	QQCreate func(ctx context.Context) (*login_qq_qr_create.Created, error)
	QQPoll   func(ctx context.Context, session login_qq_qr_create.Session) (*domain.QrLoginStatus, error)
	WXCreate func(ctx context.Context) (*login_wx_create.Session, error)
	WXPoll   func(ctx context.Context, key string) (*domain.QrLoginStatus, error)
	// PasswordLogin / SendSMSCode / SMSLogin 是 W5 新增的密码与手机验证码登录。
	PasswordLogin func(ctx context.Context, username, password string) (*domain.LoginAuthorization, error)
	SendSMSCode   func(ctx context.Context, mobile string) error
	SMSLogin      func(ctx context.Context, mobile, code string, userID *uint64) (*LoginSMSResult, error)
}

// LoginVerificationDeps 是 SSA 安全验证浮层的适配面。Info 拉验证配置；
// Submit 提交短信/图形验证回执；Browser 启动本机回环验证页并等待结果
// （open 负责用系统浏览器打开 URL）；OpenBrowser 是系统打开器。
// 全部为 nil 时登录遇挑战只显示错误，不伪造验证成功。
type LoginVerificationDeps struct {
	Info        func(ctx context.Context, eventID string) (*domain.VerificationConfiguration, error)
	Submit      func(ctx context.Context, eventID string, verifyType uint32, proof string) error
	Browser     func(ctx context.Context, eventID, appID string, open func(string) error) error
	OpenBrowser func(url string) error
}

// switchLoginMethod 切换登录方式并重新申请该方式的二维码。
func (s *Shell) switchLoginMethod(m int) {
	if m < methodKugou || m > methodSMS {
		return
	}
	s.closeVerification()
	s.stopLoginPoll()
	s.stopSMSCountdown()
	s.loginGen++ // 作废旧方式的在途结果
	s.loginMethod = m
	s.loginMethodIndex = m
	s.loginQR = nil
	s.qqLogin = qqLoginState{}
	s.wxKey = ""
	s.loginStatus = ""
	s.loginError = ""
	s.smsError = ""
	s.smsCandidates = nil
	s.smsPendingUser = 0
	s.loginBusy = false
	s.smsBusy = false
	s.smsSending = false
	s.login = loginClosed
	s.beginMethodLogin()
	s.refresh()
}

// beginMethodLogin 按当前登录方式申请二维码；密码/验证码是表单，不请求二维码。
func (s *Shell) beginMethodLogin() {
	switch s.loginMethod {
	case methodQQ:
		s.beginQQLogin()
	case methodWX:
		s.beginWXLogin()
	case methodPassword, methodSMS:
		s.login = loginClosed
		s.loginStatus = ""
	default:
		s.beginLogin()
	}
}

func (s *Shell) beginQQLogin() {
	s.loginGen++
	gen := s.loginGen
	s.stopLoginPoll()
	s.login = loginStarting
	s.loginQR = nil
	s.qqLogin = qqLoginState{}
	s.loginStatus = "正在获取 QQ 二维码…"
	if s.deps.LoginMethods.QQCreate == nil {
		s.login = loginUnavailable
		s.loginStatus = "未接入 QQ 登录服务"
		return
	}
	s.refresh()
	create := s.deps.LoginMethods.QQCreate
	go func() {
		created, err := create(context.Background())
		var bm *ui.Bitmap
		var decodeErr error
		if err == nil && created != nil && created.ImageDataURL != "" {
			bm, decodeErr = decodeDataURLBitmap(created.ImageDataURL)
		}
		s.update(func() {
			if gen != s.loginGen || !s.loginOpen || s.loginMethod != methodQQ {
				return
			}
			if err != nil {
				log.Printf("ui: 获取 QQ 二维码失败: %v", err)
				s.login = loginError
				s.loginStatus = "获取 QQ 二维码失败：" + s.briefReason(err) + "。请点「刷新二维码」重试"
				return
			}
			if created == nil {
				s.login = loginError
				s.loginStatus = "QQ 登录服务未返回二维码"
				return
			}
			if decodeErr != nil {
				log.Printf("ui: QQ 二维码图片解码失败: %v", decodeErr)
			} else {
				s.loginQR = bm
			}
			s.qqLogin = qqLoginState{session: created.Session, has: true}
			s.login = loginWaiting
			s.loginStatus = "等待 QQ 扫码…请用 QQ App 扫描二维码"
			s.startQQPoll(gen)
		})
	}()
}

func (s *Shell) beginWXLogin() {
	s.loginGen++
	gen := s.loginGen
	s.stopLoginPoll()
	s.login = loginStarting
	s.loginQR = nil
	s.wxKey = ""
	s.loginStatus = "正在获取微信二维码…"
	if s.deps.LoginMethods.WXCreate == nil {
		s.login = loginUnavailable
		s.loginStatus = "未接入微信登录服务"
		return
	}
	s.refresh()
	create := s.deps.LoginMethods.WXCreate
	go func() {
		created, err := create(context.Background())
		var bm *ui.Bitmap
		var decodeErr error
		if err == nil && created != nil && created.ImageDataURL != "" {
			bm, decodeErr = decodeDataURLBitmap(created.ImageDataURL)
		}
		s.update(func() {
			if gen != s.loginGen || !s.loginOpen || s.loginMethod != methodWX {
				return
			}
			if err != nil {
				log.Printf("ui: 获取微信二维码失败: %v", err)
				s.login = loginError
				s.loginStatus = "获取微信二维码失败：" + s.briefReason(err) + "。请点「刷新二维码」重试"
				return
			}
			if created == nil {
				s.login = loginError
				s.loginStatus = "微信登录服务未返回二维码"
				return
			}
			if decodeErr != nil {
				log.Printf("ui: 微信二维码图片解码失败: %v", decodeErr)
			} else {
				s.loginQR = bm
			}
			s.wxKey = created.Key
			s.login = loginWaiting
			s.loginStatus = "等待微信扫码…请用微信扫描二维码"
			s.startWXPoll(gen)
		})
	}()
}

func (s *Shell) startQQPoll(gen uint64) {
	poll := s.deps.LoginMethods.QQPoll
	if poll == nil || !s.qqLogin.has {
		return
	}
	session := s.qqLogin.session // 复制：goroutine 不读 UI 字段
	s.startMethodPoll(gen, methodQQ, func() (*domain.QrLoginStatus, error) {
		return poll(context.Background(), session)
	})
}

func (s *Shell) startWXPoll(gen uint64) {
	poll := s.deps.LoginMethods.WXPoll
	key := s.wxKey
	if poll == nil || key == "" {
		return
	}
	s.startMethodPoll(gen, methodWX, func() (*domain.QrLoginStatus, error) {
		return poll(context.Background(), key)
	})
}

func (s *Shell) startMethodPoll(gen uint64, method int, fetch func() (*domain.QrLoginStatus, error)) {
	stop := make(chan struct{})
	s.loginStop = stop
	go func() {
		ticker := time.NewTicker(loginPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
			status, err := fetch()
			s.update(func() { s.applyMethodPoll(gen, method, status, err) })
		}
	}()
}

// applyMethodPoll 处理一次 QQ/微信状态查询。
func (s *Shell) applyMethodPoll(gen uint64, method int, status *domain.QrLoginStatus, err error) {
	if gen != s.loginGen || !s.loginOpen || s.loginMethod != method {
		return
	}
	app := "QQ"
	if method == methodWX {
		app = "微信"
	}
	if err != nil {
		log.Printf("ui: 查询%s扫码状态失败: %v", app, err)
		s.loginStatus = "查询" + app + "扫码状态失败：" + s.briefReason(err) + "（仍在等待，稍后自动重试）"
		return
	}
	if status == nil {
		return
	}
	switch status.State {
	case domain.QrStateWaiting:
		s.login = loginWaiting
		s.loginStatus = "等待" + app + "扫码…请用" + app + "扫描二维码"
	case domain.QrStateScanned:
		s.login = loginScanned
		s.loginStatus = "已扫码，请在" + app + "中确认登录"
	case domain.QrStateAuthorized:
		s.login = loginAuthorized
		s.stopLoginPoll()
		if status.Authorization != nil {
			s.applyAuthorizedLogin(status.Authorization)
		} else {
			s.loginStatus = "已授权，但服务端没有返回账号信息；可关闭后重试"
		}
	case domain.QrStateExpired:
		s.login = loginExpired
		s.loginStatus = app + "二维码已过期，请点「刷新二维码」重新获取"
		s.stopLoginPoll()
	default:
		s.login = loginError
		s.loginStatus = "未知" + app + "扫码状态：" + string(status.State) + "。请刷新重试"
		s.stopLoginPoll()
	}
}

// applyAuthorizedLogin 是各登录方式共用的「登录成功」落点：刷新账号态并作废
// 旧账号在途请求。login 状态与停轮询由调用方先行设置。
func (s *Shell) applyAuthorizedLogin(auth *domain.QrAuthorization) {
	s.loggedIn = true
	s.authExpiredOpen = false
	s.authExpiredDismissed = false
	s.nickname = auth.Nickname
	s.avatarURL = auth.AvatarURL
	if s.nickname == "" {
		s.nickname = "已登录"
	}
	s.loginStatus = "登录成功：" + s.nickname + "。可以关闭此窗口了"
	// 账号变了，作废在途的匿名/旧账号请求；下次进入「我的」时加载。
	s.libraryGen++
	s.libraryState = stateIdle
	s.playlists = nil
	s.accountGen++
	s.accountInfo = nil
	s.accountState = stateIdle
	s.recentTab = 0
	s.cloudHistoryRows = nil
	s.cloudHistoryState = stateIdle
	s.cloudHistoryGen++
	// resetAccountScopedCaches 会把 discoveryStarted 置 false；先记录登录前是否
	// 已经打开过发现页，登录成功后再按原状态重拉，否则这里永远不执行。
	wasDiscoveryStarted := s.discoveryStarted
	s.resetAccountScopedCaches()
	s.reloadAccountScopedPage()
	if wasDiscoveryStarted {
		s.discoveryStarted = true
		s.reloadDiscovery()
	}
}

// loginMethodHint 返回登录遮罩当前方式的说明文案。
func loginMethodHint(m int) string {
	switch m {
	case methodQQ:
		return "用 QQ App 扫描二维码登录（需 QQ 授权）"
	case methodWX:
		return "用微信扫描二维码登录（需微信授权）"
	case methodPassword:
		return "使用酷狗账号和密码登录；可能需要安全验证"
	case methodSMS:
		return "使用手机号和短信验证码登录，无需密码"
	default:
		return "用酷狗 App 扫描二维码，授权后即可使用歌单与每日推荐"
	}
}
