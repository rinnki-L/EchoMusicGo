package ui

// 多账号切换 / 删除 UI（t6b item4）。挂「我的主页」账号卡下方。
//
// 切换/删除都走 services.AuthService（accounts 表 + credentials.json 镜像）。
// 操作成功后重读当前身份并清掉账号/歌单/云盘等按账号分化的缓存，让界面立即
// 反映切换后的账号，而不是继续显示上一个账号的数据。

import (
	"fmt"
	"log"

	"github.com/egoist/mygo/ui"
)

func (s *Shell) ensureAccounts() {
	if !s.loggedIn {
		s.accounts = nil
		s.accountsState = stateIdle
		s.accountsLoaded = false
		return
	}
	if s.accountsLoaded {
		return
	}
	s.loadAccounts()
}

func (s *Shell) loadAccounts() {
	s.accountsGen++
	gen := s.accountsGen
	s.accountsErr = ""
	if s.deps.Accounts == nil {
		s.accountsState = stateUnavailable
		s.accountsErr = "未接入多账号服务"
		return
	}
	s.accountsState = stateLoading
	fetch := s.deps.Accounts
	go func() {
		list, err := fetch()
		s.update(func() { s.applyAccounts(gen, list, err) })
	}()
}

func (s *Shell) applyAccounts(gen uint64, list []AccountRow, err error) {
	if gen != s.accountsGen {
		return
	}
	s.accountsLoaded = true
	if err != nil {
		log.Printf("ui: 账号列表加载失败: %v", err)
		s.accounts = nil
		s.accountsState = stateError
		s.accountsErr = s.briefReason(err)
		return
	}
	s.accounts = list
	if len(list) == 0 {
		s.accountsState = stateEmpty
		return
	}
	s.accountsState = stateLoaded
}

// switchAccount 切换到指定账号并刷新界面身份。
func (s *Shell) switchAccount(userID uint64) {
	if s.accountsBusy || s.deps.SwitchAccount == nil {
		return
	}
	s.accountsBusy = true
	s.notice = ""
	s.refresh()
	switchFn := s.deps.SwitchAccount
	go func() {
		err := switchFn(userID)
		s.update(func() {
			s.accountsBusy = false
			if err != nil {
				log.Printf("ui: 切换账号失败: %v", err)
				s.notice = "切换账号失败：" + s.briefReason(err)
				s.refresh()
				return
			}
			s.notice = "已切换账号"
			s.refreshIdentityAfterAccountChange()
			s.loadAccounts()
		})
	}()
}

// requestDeleteAccount 进入该行的二次确认态。
func (s *Shell) requestDeleteAccount(userID uint64) {
	if s.accountsBusy || s.deps.DeleteAccount == nil {
		return
	}
	s.accountsDeleteID = userID
	s.refresh()
}

func (s *Shell) cancelDeleteAccount() {
	s.accountsDeleteID = 0
	s.refresh()
}

func (s *Shell) confirmDeleteAccount(userID uint64) {
	if s.accountsBusy || s.deps.DeleteAccount == nil {
		return
	}
	s.accountsDeleteID = 0
	s.accountsBusy = true
	s.notice = ""
	s.refresh()
	del := s.deps.DeleteAccount
	go func() {
		err := del(userID)
		s.update(func() {
			s.accountsBusy = false
			if err != nil {
				log.Printf("ui: 删除账号失败: %v", err)
				s.notice = "删除账号失败：" + s.briefReason(err)
				s.refresh()
				return
			}
			s.notice = "已删除账号"
			s.refreshIdentityAfterAccountChange()
			s.loadAccounts()
		})
	}()
}

// refreshIdentityAfterAccountChange 重读当前身份，作废按账号分化的缓存并重载。
func (s *Shell) refreshIdentityAfterAccountChange() {
	if s.deps.Login.CurrentUser != nil {
		s.nickname, s.loggedIn = s.deps.Login.CurrentUser()
	}
	s.accountInfo = nil
	s.accountState = stateIdle
	s.assetInfo = nil
	s.assetState = stateIdle
	s.libraryState = stateIdle
	s.playlists = nil
	s.recentRows = nil
	s.recentState = stateIdle
	s.cloudRows.reset(stateIdle)
	s.youthRank = nil
	s.youthRankState = stateIdle
	s.youthHistory = nil
	s.youthHistoryState = stateIdle
	s.pref = nil
	s.prefState = stateIdle
	if s.loggedIn {
		s.ensureAccount()
		s.ensureLibrary()
	}
	s.refresh()
}

// accountsSection 画「我的主页」的账号切换分组。
func (s *Shell) accountsSection(c *ui.Context, t *ui.Theme) {
	if s.deps.Accounts == nil {
		return
	}
	s.ensureAccounts()
	cloudySection(c, "账号切换")
	switch s.accountsState {
	case stateLoading, stateIdle:
		ui.Text(c, "账号列表加载中…").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	case stateError:
		ui.Text(c, "账号列表加载失败："+s.accountsErr).TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	case stateUnavailable:
		ui.Text(c, s.accountsErr).TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	if len(s.accounts) == 0 {
		ui.Text(c, "还没有其他已保存的账号：再登录一个账号即可在此切换").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		for _, acc := range s.accounts {
			acc := acc
			row := ui.Row(c).FillWidth().Height(48).Gap(10).Padding(0, 12).
				Radius(CardRadius).AlignItems(ui.Center)
			row = row.Background(row.AnimateColor("bg", accountRowBg(t, acc.Active, row.Hovered()), motionAnim(motionHover)))
			row.Children(func() {
				name := acc.Nickname
				if name == "" {
					name = fmt.Sprintf("用户 %d", acc.UserID)
				}
				ui.Text(c, name).FontSize(14).FontWeight(500).Grow(1).SingleLine()
				if acc.Active {
					ui.Text(c, "当前").FontSize(12).TextColor(t.Accent)
				} else if !s.accountsBusy {
					if pillButton(c, nil, "切换", t.SurfaceHover, t.Text).Clicked() {
						s.switchAccount(acc.UserID)
					}
				}
				if !s.accountsBusy {
					if s.accountsDeleteID == acc.UserID {
						if dangerButton(c, "确认删除").Clicked() {
							s.confirmDeleteAccount(acc.UserID)
						}
						if pillButton(c, nil, "取消", t.SurfaceHover, t.Text).Clicked() {
							s.cancelDeleteAccount()
						}
					} else if iconButton(c, iconTrash, "删除账号", "从本机删除该账号").Clicked() {
						s.requestDeleteAccount(acc.UserID)
					}
				}
			})
		}
	})
}

func accountRowBg(t *ui.Theme, active, hovered bool) ui.Color {
	if active {
		return t.SurfaceHover
	}
	if hovered {
		return t.SurfaceHover.Alpha(0.6)
	}
	return ui.Transparent
}
