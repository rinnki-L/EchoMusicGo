package ui

// 多账号切换 / 删除 UI（t6b item4）。挂「我的主页」账号卡下方。
//
// 切换/删除都走 services.AuthService（accounts 表 + credentials.json 镜像）。
// 操作成功后重读当前身份并清掉账号/歌单/云盘等按账号分化的缓存，让界面立即
// 反映切换后的账号，而不是继续显示上一个账号的数据。

import (
	"fmt"
	"log"
	"strings"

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

// resetAccountScopedCaches 作废所有按账号分化的列表/收藏缓存。身份变化后必须
// 调用：这些页面的 ensure 只在 stateIdle 时加载，不重置就会把上一个账号的
// 关注/收藏视频/已购内容继续显示给新账号。
func (s *Shell) resetAccountScopedCaches() {
	s.favTracks = nil
	s.favState = stateIdle
	s.favErr = ""
	s.favGen++
	s.favList = ui.ListState{}
	s.favSingers, s.favUsers = nil, nil
	s.favFollowState = stateIdle
	s.favFollowErr = ""
	s.favFollowGen++
	s.favVideos = nil
	s.favVideoState = stateIdle
	s.favVideoErr = ""
	s.favVideoGen++
	s.favVideoPage = 0
	s.favVideoTotal = nil
	s.favVideoMore = false
	s.purchased.purSongRows = nil
	s.purchased.purSongState = stateIdle
	s.purchased.purSongErr = ""
	s.purchased.purSongGen++
	s.purchased.purSongPage = 0
	s.purchased.purSongTotal = nil
	s.purchased.purSongMore = false
	s.purchased.purSongMoreErr = ""
	s.purchased.purSongList = ui.ListState{}
	s.purchased.purAlbumRows = nil
	s.purchased.purAlbumState = stateIdle
	s.purchased.purAlbumErr = ""
	s.purchased.purAlbumGen++
	s.purchased.purAlbumPage = 0
	s.purchased.purAlbumTotal = nil
	s.purchased.purAlbumMore = false
	s.purchased.purAlbumMoreErr = ""
	// 社交关系（关注/粉丝/好友/访客/黑名单/私信）同样按账号隔离。
	for tab := 0; tab < socialTabCount; tab++ {
		s.socialGen[tab]++
		s.socialState[tab] = stateIdle
		s.socialErr[tab] = ""
		s.socialPages[tab] = nil
	}
	s.socialBlacklist = nil
	s.socialBlacklistLabel = 0
	s.socialUser = nil
	s.socialActionBusy = false
	s.socialActionErr = ""
	s.socialChatGen++
	s.socialChatOpen = false
	s.socialChatTarget = 0
	s.socialChatTag = nil
	s.socialChatState = stateIdle
	s.socialChatErr = ""
	s.socialHistory = nil
	s.socialChatText = ""
	// 私人 FM 的推荐列表也是账号数据，不能跨账号复用。
	s.fmGen++
	s.fmTracks = nil
	s.fmIndex = 0
	s.fmState = stateIdle
	s.fmErr = ""
	// 每日推荐/发现页同样按账号偏好生成；作废首帧标记让下一次进首页重拉，
	// 并清掉旧账号的每日推荐与历史日期。
	s.discoveryStarted = false
	s.daily = nil
	s.dailyState = stateEmpty
	s.dailyErr = ""
	s.dailyGen++
	s.dailyDays = nil
	s.dailyDayLabel = ""
	s.dailyHistoryGen++
	s.dailyMoreState = stateIdle
	s.dailyMoreErr = ""
	s.dailyMoreGen++
	s.sel = shellSelection{}
}

// reloadAccountScopedPage 重新拉取当前正停留的账号数据页（切换账号或登录成功
// 时调用；其它页面下次进入会按 stateIdle 自动加载）。
func (s *Shell) reloadAccountScopedPage() {
	switch s.page {
	case pageFavorites:
		s.reloadFavoritesTab()
	case pagePurchased:
		s.loadPurchasedSongs(1)
		s.loadPurchasedAlbums(1)
	}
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
	s.resetAccountScopedCaches()
	if s.loggedIn {
		s.ensureAccount()
		s.ensureLibrary()
	}
	s.reloadAccountScopedPage()
	s.refresh()
}

// accountsSection 画「我的主页」的账号切换分组。
func (s *Shell) accountsSection(c *ui.Context, t *ui.Theme) {
	s.importAccountSection(c, t)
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

// importAccountSection 画「实验性 · 粘贴导入账号」入口：粘贴 key=value 或 JSON
// 登录信息，调用 services.AuthService.ImportAccount 直接落盘为当前账号。
func (s *Shell) importAccountSection(c *ui.Context, t *ui.Theme) {
	if s.deps.ImportAccount == nil {
		return
	}
	cloudySection(c, "实验性 · 粘贴导入账号")
	ui.Text(c, "从别处粘贴登录信息（userid=…;token=… 或 JSON）。这是实验性功能，仅导入可信来源；导入后即以该账号登录。").
		TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &s.accountImportText).Label("账号导入内容").
			Placeholder("userid=…;token=… 或 JSON").Grow(1)
		if s.accountImportBusy {
			ui.Text(c, "导入中…").TextColor(t.TextMuted).FontSize(CaptionSize)
		} else if pillButton(c, nil, "导入", t.SurfaceHover, t.Text).Clicked() {
			s.importAccountPaste()
		}
	})
	if s.accountImportMsg != "" {
		ui.Text(c, s.accountImportMsg).TextColor(t.TextMuted).FontSize(CaptionSize)
	}
}

// importAccountPaste 把输入框文本交给服务异步导入；成功后刷新身份与账号列表。
func (s *Shell) importAccountPaste() {
	if s.accountImportBusy || s.deps.ImportAccount == nil {
		return
	}
	text := strings.TrimSpace(s.accountImportText)
	if text == "" {
		s.accountImportMsg = "请先粘贴账号信息"
		s.refresh()
		return
	}
	s.accountImportBusy = true
	s.accountImportMsg = ""
	s.refresh()
	importFn := s.deps.ImportAccount
	go func() {
		err := importFn(text)
		s.update(func() {
			s.accountImportBusy = false
			if err != nil {
				log.Printf("ui: 粘贴导入账号失败: %v", err)
				s.accountImportMsg = "导入失败：" + briefReason(err)
				s.refresh()
				return
			}
			s.accountImportText = ""
			s.accountImportMsg = "导入成功"
			s.refreshIdentityAfterAccountChange()
			s.loadAccounts()
		})
	}()
}
