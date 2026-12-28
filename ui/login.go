package ui

// 登录遮罩：二维码登录状态机 + 居中卡片；W5 起同一卡片也承载密码与
// 手机验证码表单（见 login_forms.go）。
//
// 状态机 waiting → scanned → authorized / expired。所有网络请求在后台
// goroutine 里跑，结果经 update 回主线程；轮询 goroutine 由 stop channel
// 结束，界面结构体里只保存普通字段与 *ui.Bitmap，不保存 Element/Context。
//
// 上游 login_qr_key 返回的二维码是 PNG data URL（domain.QrLoginSession），
// 这里解成 Bitmap 再显示。授权成功后 AuthService 已把凭证落盘，界面只需
// 刷新账号区；再拉 user_info 的 TODO 留给接线层。

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

type loginState int

const (
	loginClosed loginState = iota
	loginStarting
	loginWaiting
	loginScanned
	loginAuthorized
	loginExpired
	loginError
	loginUnavailable
)

const loginPollInterval = 2 * time.Second

// openLogin 打开遮罩并申请一张新二维码。
func (s *Shell) openLogin() {
	s.loginOpen = true
	// 每次打开回到酷狗二维码（QQ / 微信 / 密码 / 验证码需用户显式切换）。
	s.loginMethod = methodKugou
	s.loginMethodIndex = methodKugou
	s.resetLoginFormState()
	s.beginMethodLogin()
}

// beginLogin 作废旧会话并异步申请二维码。界面可立即显示「正在获取二维码」。
func (s *Shell) beginLogin() {
	s.loginGen++
	gen := s.loginGen
	s.stopLoginPoll()
	s.login = loginStarting
	s.loginKey = ""
	s.loginQR = nil
	s.loginStatus = "正在获取二维码…"

	if s.deps.Login.Start == nil {
		s.login = loginUnavailable
		s.loginStatus = "未接入登录服务，暂时无法扫码登录"
		return
	}
	s.refresh()
	start := s.deps.Login.Start
	go func() {
		key, dataURL, err := start(context.Background())
		var bm *ui.Bitmap
		var decodeErr error
		if err == nil && dataURL != "" {
			bm, decodeErr = decodeDataURLBitmap(dataURL)
		}
		s.update(func() {
			if gen != s.loginGen || !s.loginOpen {
				return
			}
			if err == nil {
				if decodeErr != nil {
					log.Printf("ui: 二维码图片解码失败: %v", decodeErr)
				} else {
					s.loginQR = bm
				}
			}
			s.applyLoginStart(gen, key, err)
			if s.login == loginWaiting {
				s.startLoginPoll(gen, key)
			}
		})
	}()
}

// applyLoginStart 是 Start 返回后的状态落点；测试直接调用它，不碰网络。
func (s *Shell) applyLoginStart(gen uint64, key string, err error) {
	if gen != s.loginGen || !s.loginOpen {
		return
	}
	if err != nil {
		log.Printf("ui: 获取登录二维码失败: %v", err)
		s.login = loginError
		s.loginStatus = "获取二维码失败：" + s.briefReason(err) + "。请点「刷新二维码」重试"
		s.stopLoginPoll()
		return
	}
	if key == "" {
		s.login = loginError
		s.loginStatus = "二维码会话无效（服务端没有返回 key），请刷新重试"
		s.stopLoginPoll()
		return
	}
	s.loginKey = key
	s.login = loginWaiting
	if s.loginQR == nil {
		s.loginStatus = "已创建二维码会话，但图片未能显示；可点「刷新二维码」重试，暂时仍可扫码"
	} else {
		s.loginStatus = "等待扫码…请用酷狗 App 扫描二维码"
	}
}

// startLoginPoll 每 2 秒查询一次扫码状态，直到终端状态或遮罩关闭。
func (s *Shell) startLoginPoll(gen uint64, key string) {
	poll := s.deps.Login.Poll
	if poll == nil {
		s.login = loginError
		s.loginStatus = "未接入扫码状态查询，无法完成登录"
		return
	}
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
			status, err := poll(context.Background(), key)
			s.update(func() { s.applyLoginPoll(gen, status, err) })
		}
	}()
}

// applyLoginPoll 处理一次状态查询。等待/已扫码继续轮询；网络错误保留
// 会话稍后重试；授权/过期/未知状态是终态，会停掉轮询。
func (s *Shell) applyLoginPoll(gen uint64, status domain.QrLoginStatus, err error) {
	if gen != s.loginGen || !s.loginOpen {
		return
	}
	if err != nil {
		// 网络抖动不结束会话：保留二维码，稍后再试。
		log.Printf("ui: 查询扫码状态失败: %v", err)
		s.loginStatus = "查询扫码状态失败：" + s.briefReason(err) + "（仍在等待，稍后自动重试）"
		return
	}
	switch status.State {
	case domain.QrStateWaiting:
		s.login = loginWaiting
		s.loginStatus = "等待扫码…请用酷狗 App 扫描二维码"
	case domain.QrStateScanned:
		s.login = loginScanned
		s.loginStatus = "已扫码，请在手机上确认登录"
	case domain.QrStateAuthorized:
		s.login = loginAuthorized
		s.stopLoginPoll()
		if auth := status.Authorization; auth != nil {
			s.applyAuthorizedLogin(auth)
		} else {
			// TODO(S3): 授权成功但没带账号信息时，接线层可再调 user_info 补昵称/头像。
			s.loginStatus = "已授权，但服务端没有返回账号信息；可关闭后重试"
		}
	case domain.QrStateExpired:
		s.login = loginExpired
		s.loginStatus = "二维码已过期，请点「刷新二维码」重新获取"
		s.stopLoginPoll()
	default:
		s.login = loginError
		s.loginStatus = fmt.Sprintf("未知扫码状态：%s。请刷新二维码重试", status.State)
		s.stopLoginPoll()
	}
}

// stopLoginPoll 结束轮询；只在 UI 线程调用，避免重复 close。
func (s *Shell) stopLoginPoll() {
	if s.loginStop != nil {
		close(s.loginStop)
		s.loginStop = nil
	}
}

// closeLogin 关闭遮罩并作废在途结果。
func (s *Shell) closeLogin() {
	s.stopLoginPoll()
	s.resetLoginFormState()
	s.loginGen++ // 丢弃迟到的二维码/状态结果
	s.loginOpen = false
	s.login = loginClosed
	s.loginStatus = ""
}

// logout 清除凭证并刷新账号区；失败只提示，不改变已显示状态。
func (s *Shell) logout() {
	if s.deps.Login.Logout == nil {
		s.notice = "未接入登录服务，无法退出登录"
		return
	}
	s.refresh()
	logout := s.deps.Login.Logout
	go func() {
		err := logout()
		s.update(func() {
			if err != nil {
				log.Printf("ui: 退出登录失败: %v", err)
				s.notice = "退出登录失败：" + s.briefReason(err)
				return
			}
			s.loggedIn = false
			s.nickname = ""
			s.avatarURL = ""
			s.authExpiredOpen = false
			s.authExpiredDismissed = false
			s.playlists = nil
			s.libraryState = stateIdle
			s.accountInfo = nil
			s.accountState = stateIdle
			s.accountGen++
			s.resetAccountScopedCaches()
			s.recentTab = 0
			s.cloudHistoryRows = nil
			s.cloudHistoryState = stateIdle
			s.cloudHistoryGen++
			s.daily = nil
			s.dailyState = stateEmpty
			s.dailyDays = nil
			s.dailyDayLabel = ""
			s.dailyMoreState = stateIdle
			s.libraryGen++ // 丢弃在途的旧账号响应
			s.dailyGen++
			s.dailyMoreGen++
			s.detailGen++
			s.detailTracks = nil
			s.detailState = stateIdle
			if s.page == pagePlaylist {
				s.page = pageLibrary
			}
			s.notice = "已退出登录"
		})
	}()
}

// decodeDataURLBitmap 把 data:image/png;base64,… 解成缩略 Bitmap。
func decodeDataURLBitmap(dataURL string) (*ui.Bitmap, error) {
	const prefix = "data:"
	if !strings.HasPrefix(dataURL, prefix) {
		return nil, fmt.Errorf("不是 data URL")
	}
	comma := strings.IndexByte(dataURL, ',')
	if comma < 0 {
		return nil, fmt.Errorf("data URL 缺少内容")
	}
	meta := dataURL[len(prefix):comma]
	if !strings.Contains(meta, ";base64") {
		return nil, fmt.Errorf("二维码不是 base64 编码")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[comma+1:])
	if err != nil {
		return nil, fmt.Errorf("二维码 base64 解码失败")
	}
	return ui.DecodeBitmapScaled(raw, 512)
}

// loginOverlay 画居中卡片：二维码 + 状态文案 + 刷新/关闭，或密码/验证码表单。
func (s *Shell) loginOverlay(c *ui.Context) {
	t := c.Theme()
	w, h := c.Size()
	const cardW float32 = 360
	cardH := float32(500)
	if s.loginMethod == methodSMS && len(s.smsCandidates) > 0 {
		cardH = 560
	}
	x := (w - cardW) / 2
	if x < 8 {
		x = 8
	}
	y := (h - cardH) / 2
	if y < 16 {
		y = 16
	}

	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.45)).
			OnClick(func() { s.closeLogin() })

		dialog := ui.Column(c).Absolute().Left(x).Top(y).Width(cardW).
			Padding(20).Gap(12)
		s.dialogPane(dialog, DialogRadius, false).Children(func() {
			ui.Text(c, "登录").FontSize(cloudySectionLargeSize).FontWeight(700).LetterSpacing(-0.4)
			if cloudySegmented(c, &s.loginMethodIndex, "扫码", "QQ", "微信", "密码", "验证") {
				s.switchLoginMethod(s.loginMethodIndex)
			}
			ui.Text(c, loginMethodHint(s.loginMethod)).
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()

			if s.login == loginAuthorized {
				ui.Row(c).Gap(12).Children(func() {
					ui.Avatar(c, s.nickname, nil)
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, s.nickname).Bold()
						ui.Text(c, "账号已登录").TextColor(t.TextMuted).FontSize(CaptionSize)
					})
				})
				if s.loginStatus != "" {
					ui.Text(c, s.loginStatus).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				}
			} else {
				switch s.loginMethod {
				case methodPassword:
					s.loginPasswordForm(c)
				case methodSMS:
					s.loginSMSForm(c)
				default:
					if s.loginQR != nil {
						ui.Image(c, s.loginQR).Width(220).Height(220).Fit(ui.Contain).AlignSelf(ui.Center)
					} else {
						ui.Box(c).Width(220).Height(220).Background(t.Surface).
							Radius(CardRadius).Center().AlignSelf(ui.Center).Children(func() {
							ui.Text(c, "二维码准备中…").TextColor(t.TextMuted)
						})
					}
					if s.loginStatus != "" {
						ui.Text(c, s.loginStatus).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if iconButton(c, iconRefresh, "刷新二维码", "刷新登录二维码").Clicked() {
							s.beginMethodLogin()
						}
					})
				}
			}

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if iconButton(c, iconClose, "关闭", "关闭登录").Clicked() {
					s.closeLogin()
				}
			})
		})
	})
}
