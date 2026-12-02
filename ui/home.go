package ui

// Cloudy 首页「为你推荐」与三个新页：每日推荐 / 排行榜 / 我的主页。
//
// 结构与视觉对齐 Cloudy 1.4.2（AGPL-3.0）：
//   - ui_pages.go:homePage —— 问候语+日期、每日推荐大卡、今日为你推荐、
//     官方榜单、推荐歌单；这里另加本项目有端点的首页区块（新歌/新碟/
//     风格推荐/编辑精选）。
//   - ui_pages.go:chartsPage —— 官方榜单 + 全部榜单。
//   - ui_user.go:userPage + ui_mine.go:minePage —— 头像/昵称/简介/会员 facts
//     + 创建/收藏歌单。
//
// 无端点的区块（私人雷达、听歌周报等）一律省略、不造假数据，见
// docs/architecture/12-home-sidebar.md。
//
// 依赖方向不变：ui 只读 Shell 状态与既有 deps，不 import services。

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// gridCardWidth 返回 cols 列卡片在当前内容宽下每张的宽度（与 cloudyCardGrid 同口径）。
func gridCardWidth(c *ui.Context, cols int) float32 {
	w, _ := c.Size()
	return (w - 2*PageInset - cloudySectionTrack*float32(cols-1)) / float32(cols)
}

// homePage 是新的 Cloudy 首页「为你推荐」。
func (s *Shell) homePage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageScroll(c, 24, func() {
			// 问候语 + 日期（时段问候 + 昵称）。
			s.discoveryGreeting(c)
			// 每日推荐大卡。
			s.homeDailySection(c, t)
			// 今日为你推荐（home_discover 歌曲卡墙）。
			s.homeTodaySection(c, t)
			// 官方榜单（官方 4 个）。
			s.officialChartsSection(c, t)
			// 推荐歌单。
			s.topPlaylistsSection(c, t)
			// 本项目有端点的其它首页区块。
			s.newSongsSection(c, t)
			s.newAlbumsSection(c, t)
			s.styleSection(c, t)
			s.editorSection(c, t)
		})
	})
}

// homeDailySection 是首页的「每日推荐」区块（大卡 + 三态）。
func (s *Shell) homeDailySection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "每日推荐")
		empty := "今天没有每日推荐：可点「刷新」重试，或稍后再看"
		if !s.loggedIn {
			empty = "每日推荐需要登录酷狗账号：点左下角「扫码登录」后即可查看"
		}
		if stateView(c, s.dailyState, s.dailyErr, empty) {
			return
		}
		s.dailyFeatureCard(c, t)
	})
}

// homeTodaySection 是「今日为你推荐」：home_discover 歌曲卡墙 + 换一批。
func (s *Shell) homeTodaySection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			cloudySectionTitle(c, "今日为你推荐")
			ui.Spacer(c).Grow(1)
			tip := "换一批：再推荐 4 首"
			if s.homeAppending {
				tip = "正在换一批…"
			}
			batch := iconButton(c, iconRefresh, "换一批", tip).
				Disabled(s.homeAppending || s.homeState != stateLoaded)
			if batch.Clicked() {
				s.appendHomeRecommendations()
			}
		})
		if stateView(c, s.homeState, s.homeErr,
			"暂时没有推荐歌曲：可点「刷新」重试，或稍后再看") {
			return
		}
		cloudyCardGrid(c, len(s.homeRows), 16, func(i int, width float32) {
			idx := i
			s.songCard(c, t, s.homeRows[i], width, func() {
				s.playRows(s.homeRows, idx)
			})
		})
		if s.homeNote != "" {
			ui.Text(c, s.homeNote).TextColor(t.TextMuted).FontSize(CaptionSize)
		}
	})
}

// officialChartsSection 是首页的「官方榜单」区块：官方 4 个榜单卡 + 全部榜单入口。
func (s *Shell) officialChartsSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Baseline).Children(func() {
			cloudySectionTitle(c, "官方榜单")
			ui.Text(c, "每日更新的排行榜").TextColor(t.TextMuted).FontSize(CaptionSize)
			ui.Spacer(c).Grow(1)
			if iconButton(c, iconForward, "全部榜单", "查看全部榜单").Clicked() {
				s.navigate(pageCharts)
			}
		})
		if msg, show := stateMessage(s.rankState, s.rankErr,
			"榜单列表为空：服务端没有返回榜单。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		official := s.ranks
		if len(official) > 4 {
			official = official[:4]
		}
		cols := min(4, max(2, cloudyColumns(c, 260)))
		width := gridCardWidth(c, cols)
		ui.Grid(c).Columns(cols).GapX(20).GapY(20).Children(func() {
			for i := range official {
				rank := official[i]
				freq := rank.UpdateFrequency
				if freq == "" {
					freq = "更新频率未知"
				}
				s.contentCard(c, t, ContentCard{
					Title:    rank.Title,
					Subtitle: freq,
					Hint:     rank.Description,
					CoverURL: rank.CoverURL,
					Width:    width,
					Cover:    CoverCard,
					OnClick:  func() { s.openRank(rank) },
				})
			}
		})
	})
}

// dailyPage 是独立的「每日推荐」页：大卡 + 完整歌曲列表。
func (s *Shell) dailyPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "每日推荐", "根据你的口味每日更新", func() {
			if iconButton(c, iconRefresh, "刷新", "刷新每日推荐").Clicked() {
				s.loadDaily()
			}
		})
		pageScroll(c, 12, func() {
			empty := "今天没有每日推荐：可点「刷新」重试，或稍后再看"
			if !s.loggedIn {
				empty = "每日推荐需要登录酷狗账号：点左下角「扫码登录」后即可查看"
			}
			if stateView(c, s.dailyState, s.dailyErr, empty) {
				return
			}
			s.dailyFeatureCard(c, t)
			playingID := s.currentSongID()
			for i := range s.daily {
				idx := i
				s.songRow(c, t, s.daily[i], idx, true, s.daily[i].Song.ID == playingID, func() {
					s.playRows(s.daily, idx)
				})
			}
		})
	})
}

// chartsPage 是独立的「排行榜」页：官方榜单 + 全部榜单。
func (s *Shell) chartsPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "排行榜", "每日更新", func() {
			if iconButton(c, iconRefresh, "刷新", "刷新排行榜").Clicked() {
				s.loadRanks()
			}
		})
		pageScroll(c, 16, func() {
			if stateView(c, s.rankState, s.rankErr,
				"榜单列表为空：服务端没有返回榜单。可点「刷新」重试") {
				return
			}
			official := s.ranks
			if len(official) > 4 {
				official = official[:4]
			}
			cols := min(4, max(2, cloudyColumns(c, 260)))
			width := gridCardWidth(c, cols)
			ui.Grid(c).Columns(cols).GapX(20).GapY(20).Children(func() {
				for i := range official {
					rank := official[i]
					freq := rank.UpdateFrequency
					if freq == "" {
						freq = "更新频率未知"
					}
					s.contentCard(c, t, ContentCard{
						Title:    rank.Title,
						Subtitle: freq,
						Hint:     rank.Description,
						CoverURL: rank.CoverURL,
						Width:    width,
						Cover:    CoverCard,
						OnClick:  func() { s.openRank(rank) },
					})
				}
			})
			if len(s.ranks) > 4 {
				cloudySection(c, "全部榜单")
				rest := s.ranks[4:]
				rc := cloudyColumns(c, 150)
				rw := gridCardWidth(c, rc)
				ui.Grid(c).Columns(rc).GapX(20).GapY(28).Children(func() {
					for i := range rest {
						rank := rest[i]
						freq := rank.UpdateFrequency
						if freq == "" {
							freq = "更新频率未知"
						}
						s.contentCard(c, t, ContentCard{
							Title:    rank.Title,
							Subtitle: freq,
							Hint:     rank.Description,
							CoverURL: rank.CoverURL,
							Width:    rw,
							Cover:    CoverCard,
							OnClick:  func() { s.openRank(rank) },
						})
					}
				})
			}
		})
	})
}

// profilePage 是「我的主页」：账号资料 facts + 创建/收藏歌单。
// 只读现有 Account（账号资料）与 MyPlaylists（歌单）两处数据。
func (s *Shell) profilePage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "我的主页", "账号资料与我的歌单", func() {
			if iconButton(c, iconRefresh, "刷新", "刷新我的主页").Clicked() {
				s.loadAccount()
				s.loadLibrary()
			}
		})
		pageScroll(c, 24, func() {
			if !s.loggedIn {
				cloudyEmpty(c, "登录后查看我的主页")
				return
			}
			// 头像 / 昵称 / 简介 / 会员徽标 / 资料事实（AccountService.Overview）。
			s.accountSection(c, t)
			// 创建 / 收藏歌单（MyPlaylists，按 Kind 拆分）。
			switch s.libraryState {
			case stateLoading:
				ui.Text(c, "歌单加载中…").TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			case stateError:
				ui.Text(c, "歌单暂时不可用："+s.libraryErr).TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			case stateUnavailable:
				return
			}
			owned, collected := s.splitPlaylists()
			if len(owned) == 0 && len(collected) == 0 {
				cloudyEmpty(c, "还没有创建或收藏歌单")
				return
			}
			s.profilePlaylistSection(c, t, "创建的歌单", owned)
			s.profilePlaylistSection(c, t, "收藏的歌单", collected)
		})
	})
}

// profilePlaylistSection 画个人页的一组歌单卡片。
func (s *Shell) profilePlaylistSection(c *ui.Context, t *ui.Theme, title string, rows []PlaylistRow) {
	if len(rows) == 0 {
		return
	}
	cloudySection(c, title)
	cols := cloudyColumns(c, 168)
	width := gridCardWidth(c, cols)
	ui.Grid(c).Columns(cols).GapX(20).GapY(28).Children(func() {
		for i := range rows {
			row := rows[i]
			sub := fmt.Sprintf("%d 首", row.SongCount)
			s.contentCard(c, t, ContentCard{
				Title:    row.Title,
				Subtitle: sub,
				CoverURL: row.CoverURL,
				Width:    width,
				Cover:    CoverCard,
				OnClick:  func() { s.openPlaylist(row) },
			})
		}
	})
}
