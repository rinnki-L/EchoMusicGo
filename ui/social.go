package ui

// 社交关系界面（feat/t7-social）：「我的主页」内的关注/粉丝/好友/访客/黑名单
// 分页 + 用户主页浮层 + 私信抽屉。
//
// 数据来自 ShellDeps.Social（services.SocialService 的适配），三态与其他页同一
// 纪律：loading / error / empty / unavailable 显式区分，未接线显示「未接入」，
// 不伪造行。ui 不 import services：所有端点能力都是注入的函数类型
// （见 docs/architecture/01-architecture.md 分层）。

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"
)

// --- 界面 view model（由 main/wiredeps 从 services 适配而来）---

// SocialUserView 是一个社交用户行。
type SocialUserView struct {
	Key              string
	UserID           uint64
	ArtistID         *uint64
	Nickname         string
	AvatarURL        string
	Description      string
	Grade            *uint32
	Following        *bool
	Mutual           *bool
	VisitedAtSeconds *uint64
	SuperActive      bool
	DeluxeActive     bool
	Badges           []string
}

// SocialListPage 是一页社交用户列表。
type SocialListPage struct {
	Users        []SocialUserView
	Total        *uint64
	NextPage     *uint32
	VisitorCount *uint64
}

// SocialBlacklistItem 是一条黑名单记录。
type SocialBlacklistItem struct {
	Key       string
	Name      string
	MixSongID string
	CreatedAt string
}

// SocialBlacklistPage 是一页黑名单。
type SocialBlacklistPage struct {
	Items []SocialBlacklistItem
	Total *uint64
}

// SocialMessageView 是一条私信。
type SocialMessageView struct {
	ID         string
	SenderID   uint64
	SenderName string
	Text       string
	SentAt     *uint64
}

// SocialHistoryView 是与某人的私信历史。
type SocialHistoryView struct {
	Messages []SocialMessageView
	Ended    bool
}

// SocialDeps 是社交界面需要的端点能力（nil 项显示「未接入」）。
type SocialDeps struct {
	Following       func(ctx context.Context) (*SocialListPage, error)
	Fans            func(ctx context.Context) (*SocialListPage, error)
	Friends         func(ctx context.Context) (*SocialListPage, error)
	Visitors        func(ctx context.Context) (*SocialListPage, error)
	Blacklist       func(ctx context.Context, label string, page, pageSize uint32) (*SocialBlacklistPage, error)
	Follow          func(ctx context.Context, target uint64) (following bool, mutual *bool, already bool, err error)
	Unfollow        func(ctx context.Context, target uint64) error
	FollowArtist    func(ctx context.Context, id uint64) error
	UnfollowArtist  func(ctx context.Context, id uint64) error
	RemoveBlacklist func(ctx context.Context, label, key, name string) error
	Messages        func(ctx context.Context, target uint64, tag *string) (*SocialHistoryView, error)
	SendMessage     func(ctx context.Context, target uint64, tag *string, text, nickname string) error
}

// 社交分页的五个页签。
const (
	socialTabFollowing = iota
	socialTabFans
	socialTabFriends
	socialTabVisitors
	socialTabBlacklist
	socialTabCount
)

var socialTabLabels = []string{"关注", "粉丝", "好友", "访客", "黑名单"}

// shellSocial 收纳社交界面的状态（匿名嵌入 Shell，s.field 访问不变）。
type shellSocial struct {
	socialTab int

	socialGen   [socialTabCount]uint64
	socialState [socialTabCount]searchState
	socialErr   [socialTabCount]string

	socialPages [socialTabCount]*SocialListPage
	// 黑名单单独存（带 song/singer 子切换）。
	socialBlacklist      *SocialBlacklistPage
	socialBlacklistLabel int // 0=song 1=singer

	socialUser       *SocialUserView
	socialActionBusy bool
	socialActionErr  string

	socialChatOpen   bool
	socialChatTarget uint64
	socialChatTag    *string
	socialChatGen    uint64
	socialChatState  searchState
	socialChatErr    string
	socialHistory    *SocialHistoryView
	socialChatText   string
}

// ensureSocial 首次进入「我的主页」时加载当前页签。
func (s *Shell) ensureSocial() {
	if !s.loggedIn || s.deps.Social == nil {
		return
	}
	if s.socialState[s.socialTab] == stateIdle {
		s.loadSocialTab(s.socialTab)
	}
}

func (s *Shell) socialBlacklistLabelName() string {
	if s.socialBlacklistLabel == 1 {
		return "singer"
	}
	return "song"
}

// loadSocialTab 进入加载态并异步拉取当前页签数据。
func (s *Shell) loadSocialTab(tab int) {
	deps := s.deps.Social
	if deps == nil {
		s.socialState[tab] = stateUnavailable
		s.socialErr[tab] = "未接入社交服务"
		return
	}
	s.socialGen[tab]++
	gen := s.socialGen[tab]
	s.socialState[tab] = stateLoading
	s.socialErr[tab] = ""
	ctx := context.Background()

	switch tab {
	case socialTabFollowing, socialTabFans, socialTabFriends, socialTabVisitors:
		var fetch func(context.Context) (*SocialListPage, error)
		switch tab {
		case socialTabFollowing:
			fetch = deps.Following
		case socialTabFans:
			fetch = deps.Fans
		case socialTabFriends:
			fetch = deps.Friends
		case socialTabVisitors:
			fetch = deps.Visitors
		}
		if fetch == nil {
			s.socialState[tab] = stateUnavailable
			s.socialErr[tab] = "未接入社交服务"
			return
		}
		go func() {
			page, err := fetch(ctx)
			s.update(func() { s.applySocialList(gen, tab, page, err) })
		}()
	case socialTabBlacklist:
		if deps.Blacklist == nil {
			s.socialState[tab] = stateUnavailable
			s.socialErr[tab] = "未接入黑名单服务"
			return
		}
		fetch := deps.Blacklist
		label := s.socialBlacklistLabelName()
		go func() {
			page, err := fetch(ctx, label, 1, 100)
			s.update(func() { s.applySocialBlacklist(gen, page, err) })
		}()
	default:
		s.socialState[tab] = stateIdle
	}
}

func (s *Shell) applySocialList(gen uint64, tab int, page *SocialListPage, err error) {
	if gen != s.socialGen[tab] {
		// 过期响应（该页签已被更新的请求取代）：丢弃。若它不是当前页签且仍停在
		// loading，复位为 idle 以便下次进入重拉；若是当前页签则保持不动，交给更新
		// 的在途请求收尾，避免「复位→下一帧立刻重拉」的逐帧死循环。
		if tab != s.socialTab && s.socialState[tab] == stateLoading {
			s.socialState[tab] = stateIdle
		}
		return
	}
	if err != nil {
		log.Printf("ui: 社交列表加载失败: %v", err)
		s.socialState[tab] = stateError
		s.socialErr[tab] = briefReason(err)
		return
	}
	if page == nil || len(page.Users) == 0 {
		s.socialPages[tab] = nil
		s.socialState[tab] = stateEmpty
		return
	}
	s.socialPages[tab] = page
	s.socialState[tab] = stateLoaded
}

func (s *Shell) applySocialBlacklist(gen uint64, page *SocialBlacklistPage, err error) {
	if gen != s.socialGen[socialTabBlacklist] {
		// 过期响应：黑名单不是当前页签且仍 loading 时复位 idle（同上，避免死循环）。
		if socialTabBlacklist != s.socialTab && s.socialState[socialTabBlacklist] == stateLoading {
			s.socialState[socialTabBlacklist] = stateIdle
		}
		return
	}
	if err != nil {
		log.Printf("ui: 黑名单加载失败: %v", err)
		s.socialState[socialTabBlacklist] = stateError
		s.socialErr[socialTabBlacklist] = briefReason(err)
		return
	}
	if page == nil || len(page.Items) == 0 {
		s.socialBlacklist = nil
		s.socialState[socialTabBlacklist] = stateEmpty
		return
	}
	s.socialBlacklist = page
	s.socialState[socialTabBlacklist] = stateLoaded
}

// --- 动作 ---

// openSocialUser 打开用户主页浮层。
func (s *Shell) openSocialUser(u SocialUserView) {
	s.socialUser = &u
	s.socialActionErr = ""
}

func (s *Shell) closeSocialUser() {
	s.socialUser = nil
	s.socialActionBusy = false
	s.socialActionErr = ""
}

func socialUserFollowing(u *SocialUserView) bool {
	return u.Following != nil && *u.Following
}

// toggleSocialFollow 关注/取关当前用户主页里的人（歌手走歌手端点）。
func (s *Shell) toggleSocialFollow() {
	u := s.socialUser
	deps := s.deps.Social
	if u == nil || deps == nil || s.socialActionBusy {
		return
	}
	following := socialUserFollowing(u)
	// 歌手条目（userid=0 但有 artist_id）走歌手关注端点。
	isArtist := u.UserID == 0 && u.ArtistID != nil
	var run func() error
	switch {
	case isArtist && following && deps.UnfollowArtist != nil:
		id := *u.ArtistID
		run = func() error { return deps.UnfollowArtist(context.Background(), id) }
	case isArtist && !following && deps.FollowArtist != nil:
		id := *u.ArtistID
		run = func() error { return deps.FollowArtist(context.Background(), id) }
	case !isArtist && following && deps.Unfollow != nil:
		target := u.UserID
		run = func() error { return deps.Unfollow(context.Background(), target) }
	case !isArtist && !following && deps.Follow != nil:
		target := u.UserID
		run = func() error {
			_, _, _, err := deps.Follow(context.Background(), target)
			return err
		}
	default:
		s.socialActionErr = "未接入关注服务"
		return
	}
	s.socialActionBusy = true
	s.socialActionErr = ""
	go func() {
		err := run()
		s.update(func() {
			s.socialActionBusy = false
			if err != nil {
				s.socialActionErr = briefReason(err)
				return
			}
			if s.socialUser != nil {
				next := !following
				s.socialUser.Following = &next
			}
			// 关系变了，让列表下次重新拉。
			s.invalidateSocialLists()
		})
	}()
}

// invalidateSocialLists 把用户列表页签置回 idle，下次进入重新拉。
func (s *Shell) invalidateSocialLists() {
	for _, tab := range []int{socialTabFollowing, socialTabFans, socialTabFriends, socialTabVisitors} {
		s.socialState[tab] = stateIdle
	}
}

// openSocialChat 打开与某个用户的私信抽屉。
func (s *Shell) openSocialChat(u SocialUserView, tag *string) {
	if u.UserID == 0 || s.deps.Social == nil || s.deps.Social.Messages == nil {
		return
	}
	s.socialChatOpen = true
	s.socialChatTarget = u.UserID
	s.socialChatTag = tag
	s.socialChatText = ""
	s.loadSocialMessages()
}

func (s *Shell) closeSocialChat() {
	s.socialChatOpen = false
	s.socialChatState = stateIdle
	s.socialHistory = nil
	s.socialChatErr = ""
}

func (s *Shell) loadSocialMessages() {
	deps := s.deps.Social
	if deps == nil || deps.Messages == nil {
		s.socialChatState = stateUnavailable
		s.socialChatErr = "未接入私信服务"
		return
	}
	s.socialChatGen++
	gen := s.socialChatGen
	s.socialChatState = stateLoading
	s.socialChatErr = ""
	target, tag := s.socialChatTarget, s.socialChatTag
	go func() {
		hist, err := deps.Messages(context.Background(), target, tag)
		s.update(func() { s.applySocialMessages(gen, hist, err) })
	}()
}

func (s *Shell) applySocialMessages(gen uint64, hist *SocialHistoryView, err error) {
	if gen != s.socialChatGen {
		return
	}
	if err != nil {
		log.Printf("ui: 私信加载失败: %v", err)
		s.socialChatState = stateError
		s.socialChatErr = briefReason(err)
		return
	}
	if hist == nil || len(hist.Messages) == 0 {
		s.socialHistory = hist
		s.socialChatState = stateEmpty
		return
	}
	s.socialHistory = hist
	s.socialChatState = stateLoaded
}

// sendSocialMessage 发送当前输入框的私信。
func (s *Shell) sendSocialMessage() {
	deps := s.deps.Social
	text := strings.TrimSpace(s.socialChatText)
	if deps == nil || deps.SendMessage == nil || text == "" || s.socialActionBusy {
		return
	}
	s.socialActionBusy = true
	s.socialChatErr = ""
	target, tag := s.socialChatTarget, s.socialChatTag
	nickname := s.accountDisplayName()
	go func() {
		err := deps.SendMessage(context.Background(), target, tag, text, nickname)
		s.update(func() {
			s.socialActionBusy = false
			if err != nil {
				s.socialChatErr = briefReason(err)
				return
			}
			s.socialChatText = ""
			s.loadSocialMessages()
		})
	}()
}

// removeBlacklistItem 把一条记录移出黑名单。
func (s *Shell) removeBlacklistItem(item SocialBlacklistItem) {
	deps := s.deps.Social
	if deps == nil || deps.RemoveBlacklist == nil || s.socialActionBusy {
		return
	}
	s.socialActionBusy = true
	s.socialActionErr = ""
	label := s.socialBlacklistLabelName()
	go func() {
		err := deps.RemoveBlacklist(context.Background(), label, item.Key, item.Name)
		s.update(func() {
			s.socialActionBusy = false
			if err != nil {
				s.socialActionErr = briefReason(err)
				return
			}
			s.socialState[socialTabBlacklist] = stateIdle
			s.loadSocialTab(socialTabBlacklist)
		})
	}()
}

// --- 渲染 ---

// socialSection 在「我的主页」里画社交关系区（页签 + 列表）。
func (s *Shell) socialSection(c *ui.Context, t *ui.Theme) {
	if !s.loggedIn {
		return
	}
	ui.Column(c).MarginTop(34).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			cloudySectionTitle(c, "社交关系")
			ui.Box(c).Grow(1)
			cloudySegmented(c, &s.socialTab, socialTabLabels...)
		})
		if s.deps.Social == nil {
			ui.Text(c, "未接入社交服务").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		// 切页签时懒加载（首次进入或关系变更后 idle）。
		if s.socialState[s.socialTab] == stateIdle {
			s.loadSocialTab(s.socialTab)
		}
		tab := s.socialTab
		if tab == socialTabBlacklist {
			s.socialBlacklistControls(c, t)
		}
		if s.socialActionErr != "" {
			ui.Text(c, "操作失败："+s.socialActionErr).TextColor(t.TextMuted).FontSize(CaptionSize)
		}
		if stateView(c, s.socialState[tab], s.socialErr[tab], s.socialEmptyText(tab)) {
			return
		}
		if tab == socialTabBlacklist {
			s.socialBlacklistList(c, t)
			return
		}
		s.socialUserList(c, t, s.socialPages[tab])
	})
}

func (s *Shell) socialEmptyText(tab int) string {
	switch tab {
	case socialTabFollowing:
		return "还没有关注任何人"
	case socialTabFans:
		return "还没有粉丝"
	case socialTabFriends:
		return "还没有互相关注的好友"
	case socialTabVisitors:
		return "最近还没有访客"
	case socialTabBlacklist:
		return "黑名单是空的"
	}
	return "暂无数据"
}

func (s *Shell) socialBlacklistControls(c *ui.Context, t *ui.Theme) {
	labels := []string{"歌曲", "歌手"}
	if cloudySegmented(c, &s.socialBlacklistLabel, labels...) {
		s.socialState[socialTabBlacklist] = stateIdle
		s.loadSocialTab(socialTabBlacklist)
	}
	if s.socialBlacklist != nil && s.socialBlacklist.Total != nil {
		ui.Text(c, fmt.Sprintf("共 %d 条", *s.socialBlacklist.Total)).
			TextColor(t.TextMuted).FontSize(CaptionSize)
	}
}

func (s *Shell) socialUserList(c *ui.Context, t *ui.Theme, page *SocialListPage) {
	if page == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		for _, u := range page.Users {
			u := u
			s.socialUserRow(c, t, u)
		}
	})
	if page.Summary() != "" {
		ui.Text(c, page.Summary()).TextColor(t.TextMuted).FontSize(12).MarginTop(4)
	}
}

// Summary 是列表底部的一行统计提示（关注/访客等）。
func (p *SocialListPage) Summary() string {
	if p == nil {
		return ""
	}
	if p.VisitorCount != nil {
		return fmt.Sprintf("共 %d 人访问过你", *p.VisitorCount)
	}
	if p.Total != nil {
		return fmt.Sprintf("共 %d 人", *p.Total)
	}
	return ""
}

func (s *Shell) socialUserRow(c *ui.Context, t *ui.Theme, u SocialUserView) {
	name := u.Nickname
	if strings.TrimSpace(name) == "" {
		name = "未知用户"
	}
	var avatar *ui.Bitmap
	if u.AvatarURL != "" {
		s.covers.request(u.AvatarURL)
		avatar = s.covers.get(u.AvatarURL)
	}
	row := ui.ButtonBase(c.Key("social-"+u.Key)).FillWidth().Height(52).Padding(6, 10).
		Gap(12).Radius(12).AlignItems(ui.Center).FocusRing(false).Label(name)
	if row.Hovered() {
		row = row.Background(t.Surface)
	}
	row.Children(func() {
		ui.Avatar(c, name, avatar)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(6).Children(func() {
				ui.Text(c, name).FontSize(14).FontWeight(600).SingleLine().MinWidth(0)
				if u.SuperActive {
					ui.Text(c, "豪华VIP").FontSize(10.5).TextColor(t.Accent)
				}
				for _, b := range u.Badges {
					ui.Text(c, b).FontSize(10.5).TextColor(t.TextMuted)
				}
			})
			line := strings.TrimSpace(u.Description)
			if line == "" {
				line = socialUserSubtitle(u)
			}
			if line != "" {
				ui.Text(c, line).FontSize(12.5).TextColor(t.TextMuted).SingleLine().MinWidth(0)
			}
		})
		ui.Text(c, socialFollowLabel(u)).FontSize(12).TextColor(t.TextMuted).Shrink(0)
	})
	if row.Clicked() {
		s.openSocialUser(u)
	}
}

// socialUserSubtitle 在没有简介时给出可读的关系提示。
func socialUserSubtitle(u SocialUserView) string {
	if u.VisitedAtSeconds != nil {
		return "最近来访"
	}
	if u.Mutual != nil && *u.Mutual {
		return "互相关注"
	}
	return ""
}

func socialFollowLabel(u SocialUserView) string {
	if u.UserID == 0 && u.ArtistID != nil {
		return "歌手"
	}
	if u.Following != nil && *u.Following {
		return "已关注"
	}
	return "关注"
}

func (s *Shell) socialBlacklistList(c *ui.Context, t *ui.Theme) {
	page := s.socialBlacklist
	if page == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		for _, item := range page.Items {
			item := item
			name := item.Name
			if strings.TrimSpace(name) == "" {
				name = item.Key
			}
			row := ui.Row(c).FillWidth().Height(44).Padding(4, 10).Gap(12).AlignItems(ui.Center)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, name).FontSize(13.5).SingleLine().MinWidth(0)
				if item.CreatedAt != "" {
					ui.Text(c, "加入于 "+item.CreatedAt).FontSize(11.5).TextColor(t.TextMuted)
				}
			})
			if pillButton(c, nil, "移出", t.SurfaceHover, t.Text).Clicked() {
				s.removeBlacklistItem(item)
			}
			_ = row
		}
	})
}

// socialUserOverlay 画用户主页浮层（头像/资料/关注/私信）。
func (s *Shell) socialUserOverlay(c *ui.Context) {
	u := s.socialUser
	if u == nil {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.28)).OnClick(func() { s.closeSocialUser() })
		card := ui.Column(c).Absolute().Width(420).Padding(22).Gap(14).
			Left((w - 420) / 2).Top(max(float32(80), (h-360)/2))
		s.pane(card, PaneRadius, false).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, "用户主页").FontSize(SectionSize).FontWeight(700).Grow(1)
				if iconButton(c, iconClose, "关闭", "关闭用户主页").Clicked() {
					s.closeSocialUser()
				}
			})
			name := u.Nickname
			if strings.TrimSpace(name) == "" {
				name = "未知用户"
			}
			var avatar *ui.Bitmap
			if u.AvatarURL != "" {
				s.covers.request(u.AvatarURL)
				avatar = s.covers.get(u.AvatarURL)
			}
			ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Avatar(c, name, avatar)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, name).FontSize(18).FontWeight(700).SingleLine().MinWidth(0)
					if d := strings.TrimSpace(u.Description); d != "" {
						ui.Text(c, d).FontSize(12.5).TextColor(t.TextMuted).Wrap().MaxLines(3)
					}
					if len(u.Badges) > 0 {
						ui.Text(c, strings.Join(u.Badges, " · ")).FontSize(11.5).TextColor(t.TextMuted)
					}
				})
			})
			// 资料事实。
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				if u.Grade != nil {
					ui.Text(c, fmt.Sprintf("等级 %d", *u.Grade)).FontSize(12.5).TextColor(t.TextMuted)
				}
				ui.Text(c, "用户 ID "+socialIDText(*u)).FontSize(12.5).TextColor(t.TextMuted)
			})
			if s.socialActionErr != "" {
				ui.Text(c, "操作失败："+s.socialActionErr).FontSize(CaptionSize).TextColor(t.TextMuted)
			}
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				followLabel := "关注"
				if socialUserFollowing(u) {
					followLabel = "已关注 · 取消"
				}
				bg := t.Accent
				fg := t.AccentText
				if socialUserFollowing(u) {
					bg, fg = t.SurfaceHover, t.Text
				}
				if pillButton(c, nil, followLabel, bg, fg).Clicked() {
					s.toggleSocialFollow()
				}
				canChat := false
				if u.UserID != 0 {
					canChat = true
				}
				if canChat && pillButton(c, nil, "私信", t.SurfaceHover, t.Text).Clicked() {
					s.openSocialChat(*u, nil)
				}
			})
		})
	})
}

// socialChatDrawer 画私信抽屉（历史 + 输入）。
func (s *Shell) socialChatDrawer(c *ui.Context) {
	if !s.socialChatOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.22)).OnClick(func() { s.closeSocialChat() })
		drawer := ui.Column(c).Absolute().Right(0).Top(0).Width(400).Height(h).
			Padding(14).Gap(8)
		s.pane(drawer, PaneRadius, false).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "私信").FontSize(SectionSize).FontWeight(700).Grow(1)
				if iconButton(c, iconClose, "关闭", "关闭私信").Clicked() {
					s.closeSocialChat()
				}
			})
			if s.socialChatErr != "" {
				ui.Text(c, "发送失败："+s.socialChatErr).FontSize(CaptionSize).TextColor(t.TextMuted)
			}
			if stateView(c, s.socialChatState, s.socialChatErr, "还没有私信，打个招呼吧") {
				// 空态/加载态仍保留输入框（可立即发第一句）。
			} else if s.socialHistory != nil {
				ui.Column(c).FillWidth().Grow(1).Gap(8).Children(func() {
					for _, m := range s.socialHistory.Messages {
						socialMessageBubble(c, t, m)
					}
				})
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &s.socialChatText).Placeholder("输入私信…").Label("私信内容").Grow(1)
				if pillButton(c, nil, "发送", t.Accent, t.AccentText).Clicked() {
					s.sendSocialMessage()
				}
			})
			if s.socialActionBusy {
				ui.Text(c, "发送中…").FontSize(CaptionSize).TextColor(t.TextMuted)
			}
		})
	})
}

func socialMessageBubble(c *ui.Context, t *ui.Theme, m SocialMessageView) {
	who := m.SenderName
	if strings.TrimSpace(who) == "" {
		who = "对方"
	}
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		ui.Text(c, who).FontSize(11.5).TextColor(t.TextMuted)
		ui.Text(c, m.Text).FontSize(13.5).Wrap()
	})
}

func socialIDText(u SocialUserView) string {
	if u.UserID != 0 {
		return fmt.Sprintf("%d", u.UserID)
	}
	if u.ArtistID != nil {
		return fmt.Sprintf("歌手 %d", *u.ArtistID)
	}
	return "-"
}
