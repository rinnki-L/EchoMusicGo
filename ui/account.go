package ui

// 「我的」页顶部账号卡片：昵称 / 会员徽标 / 资料事实 / 身份标签。
//
// 数据来自 services.AccountService.Overview（user_detail + user_info +
// user_vip_detail 合并），三态与其他页同一纪律：loading / error / unavailable
// 显式区分；部分区块失败只在卡片底部留一行提示，不整页失败。
//
// 只在登录后加载；登录/退出时作废在途请求（见 login.go 的 loginGen 同款处理）。

import (
	"context"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"
)

// AccountFact 是一条「标签 / 值」资料事实。
type AccountFact struct {
	Label string
	Value string
}

// AccountInfo 是账号卡片的展示数据（services.AccountOverview 的适配目标）。
type AccountInfo struct {
	Nickname  string
	AvatarURL string
	Biography string
	Badge     string
	Facts     []AccountFact
	Failures  []string
}

// ensureAccount 只在登录后、第一次进入「我的」时加载。
func (s *Shell) ensureAccount() {
	if !s.loggedIn || s.accountState != stateIdle {
		return
	}
	s.loadAccount()
}

// loadAccount 进入加载态并异步拉取账号资料。
func (s *Shell) loadAccount() {
	s.accountGen++
	gen := s.accountGen
	s.accountErr = ""
	if s.deps.Account == nil {
		s.accountState = stateUnavailable
		s.accountErr = "未接入账号资料服务"
		return
	}
	s.accountState = stateLoading
	fetch := s.deps.Account
	go func() {
		info, err := fetch(context.Background())
		s.update(func() { s.applyAccount(gen, info, err) })
	}()
}

func (s *Shell) applyAccount(gen uint64, info *AccountInfo, err error) {
	if gen != s.accountGen {
		return
	}
	if err != nil {
		// 资料卡失败不影响歌单列表：只记日志 + 卡片上一行原因。
		log.Printf("ui: 账号资料加载失败: %v", err)
		s.accountState = stateError
		s.accountErr = s.briefReason(err)
		return
	}
	if info == nil {
		s.accountState = stateEmpty
		s.accountErr = ""
		return
	}
	s.accountInfo = info
	s.accountState = stateLoaded
}

// accountSection 画账号卡片。未登录时不渲染（登录引导在歌单区）。
func (s *Shell) accountSection(c *ui.Context, t *ui.Theme) {
	if !s.loggedIn {
		return
	}
	name := s.accountDisplayName()
	var avatar *ui.Bitmap
	if url := s.accountAvatarURL(); url != "" {
		// 与封面同一份缓存：未命中只起一次后台下载，不阻塞本帧。
		s.covers.request(url)
		avatar = s.covers.get(url)
	}
	ui.Row(c).FillWidth().Padding(12).Gap(12).Background(t.Surface).
		Radius(CardRadius).Children(func() {
		ui.Avatar(c, name, avatar)
		ui.Column(c).Gap(4).Grow(1).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, name).FontSize(cloudySectionLargeSize).FontWeight(700).LetterSpacing(-0.4).MaxLines(1)
				if badge := s.accountBadge(); badge != "" {
					ui.Text(c, badge).FontSize(CaptionSize).TextColor(t.Accent)
				}
			})
			if s.accountInfo != nil && strings.TrimSpace(s.accountInfo.Biography) != "" {
				ui.Text(c, s.accountInfo.Biography).TextColor(t.TextMuted).
					FontSize(CaptionSize).MaxLines(2).Wrap()
			}
			s.accountStats(c, t)
			s.accountStatusLine(c, t)
		})
	})
}

// accountDisplayName 优先用资料里的昵称（可能比登录快照新），其次登录昵称。
func (s *Shell) accountDisplayName() string {
	if s.accountInfo != nil && strings.TrimSpace(s.accountInfo.Nickname) != "" {
		return s.accountInfo.Nickname
	}
	if strings.TrimSpace(s.nickname) != "" {
		return s.nickname
	}
	return "已登录"
}

// accountAvatarURL 优先用资料里的头像，其次登录快照里的头像。
func (s *Shell) accountAvatarURL() string {
	if s.accountInfo != nil && strings.TrimSpace(s.accountInfo.AvatarURL) != "" {
		return s.accountInfo.AvatarURL
	}
	return strings.TrimSpace(s.avatarURL)
}

func (s *Shell) accountBadge() string {
	if s.accountInfo == nil {
		return ""
	}
	return strings.TrimSpace(s.accountInfo.Badge)
}

// accountStats 把账号资料事实渲染成一组统计小卡片（关注/粉丝/听歌时长/等级等）。
func (s *Shell) accountStats(c *ui.Context, t *ui.Theme) {
	if s.accountInfo == nil {
		return
	}
	facts := make([]AccountFact, 0, len(s.accountInfo.Facts))
	for _, f := range s.accountInfo.Facts {
		if strings.TrimSpace(f.Value) != "" {
			facts = append(facts, f)
		}
	}
	if len(facts) == 0 {
		return
	}
	ui.Row(c).FillWidth().Wrap().Gap(8).Margin(4, 0, 0, 0).Children(func() {
		for _, f := range facts {
			label := strings.TrimSpace(f.Label)
			value := strings.TrimSpace(f.Value)
			ui.Column(c).Gap(1).Padding(8, 10).Radius(ControlRadius).
				Background(t.SurfaceHover).Children(func() {
				if label != "" {
					ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
				}
				ui.Text(c, value).FontSize(13.5).FontWeight(600)
			})
		}
	})
}

// accountFactsText 把事实拼成「标签 值  ·  …」；空值/空事实返回空串。
func accountFactsText(facts []AccountFact) string {
	parts := make([]string, 0, len(facts))
	for _, fact := range facts {
		value := strings.TrimSpace(fact.Value)
		if value == "" {
			continue
		}
		label := strings.TrimSpace(fact.Label)
		if label == "" {
			parts = append(parts, value)
			continue
		}
		parts = append(parts, label+" "+value)
	}
	return strings.Join(parts, "  ·  ")
}

// accountStatusLine 显示加载/失败状态；成功时不占空间。
func (s *Shell) accountStatusLine(c *ui.Context, t *ui.Theme) {
	if stateView(c, s.accountState, s.accountErr, "账号资料为空：服务端没有返回资料", stateViewText{
		loading:     "账号资料加载中…",
		errorMsg:    "账号资料暂时不可用：" + s.accountErr,
		unavailable: s.accountErr,
	}) {
		return
	}
	if s.accountState != stateLoaded {
		return
	}
	if len(s.accountInfo.Failures) > 0 {
		ui.Text(c, "部分资料不可用："+strings.Join(s.accountInfo.Failures, "；")).
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	}
}
