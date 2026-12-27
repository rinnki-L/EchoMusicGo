package ui

// Cloudy 首页「为你推荐」与三个新页：每日推荐 / 排行榜 / 我的主页。
//
// 结构与视觉对齐 Cloudy 1.4.2（AGPL-3.0）：
//   - ui_pages.go:homePage —— 问候语+日期、台历 deck（ui_deck.go:homeDeck）、
//     今日为你推荐歌单网格（ui_style_daily.go:recommendedGrid）、官方榜单
//     试听卡（ui_pages.go:chartCard）；这里另加本项目有端点的首页区块
//     （编辑精选/新歌/新碟/风格推荐）。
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
	"math/rand"
	"time"

	"github.com/egoist/mygo/ui"
)

// homeContentWidth 是「为你推荐」页的实际内容宽度：c.Size() 给的是窗口宽，
// 内容区还要去掉侧栏与两侧页边距（Cloudy a.pageWidth）。
func (s *Shell) homeContentWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	return w - s.sidebarWidthNow() - 2*PageInset
}

// homeColumns 是 Cloudy a.columns 的本页口径（去掉侧栏后的内容宽度）。
func (s *Shell) homeColumns(c *ui.Context, min float32) int {
	inner := s.homeContentWidth(c)
	return max(2, int((inner+cloudySectionTrack)/(min+cloudySectionTrack)))
}

// homeCardWidth 是 cols 列平分内容宽度后每张卡片的宽度。
func (s *Shell) homeCardWidth(c *ui.Context, cols int) float32 {
	return (s.homeContentWidth(c) - cloudySectionTrack*float32(cols-1)) / float32(cols)
}

// homePage 是新的 Cloudy 首页「为你推荐」。
func (s *Shell) homePage(c *ui.Context) {
	t := c.Theme()
	// 榜单卡要前 3 首真实试听（rank_audio）；同一代榜单只拉一次。
	s.ensureRankPreviews()
	s.ensureScenes()
	s.ensureDiscoveryCards()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		// 区块间距按 Cloudy section 的 Margin(34,0,14,0)：页内 gap 交给
		// 各区块自己的 MarginTop(34)，问候语到 deck 只留 heading 的 18。
		pageScroll(c, 0, func() {
			// 问候语 + 日期（时段问候 + 昵称）。
			s.discoveryGreeting(c)
			// 台历式 deck：每日推荐 / 为你推荐 / 官方榜单 / 私人 FM。
			s.homeDeck(c)
			// 今日为你推荐（Cloudy recommendedGrid；复用 top_playlists）。
			s.homeTodayPlaylists(c, t)
			// 官方榜单（Cloudy chartCard：84×84 封面 + 前 3 首真实试听）。
			s.officialChartsSection(c, t)
			// 本项目有端点的其它首页区块；顺序按 Cloudy「区块 → 更多内容」。
			for _, section := range []func(){
				func() { s.editorSection(c, t) },
				func() { s.newSongsSection(c, t) },
				func() { s.newAlbumsSection(c, t) },
			} {
				ui.Column(c).MarginTop(34).Children(section)
			}
			// item7：概念场景（场景切换 + 推荐流）。
			ui.Column(c).MarginTop(34).Children(func() { s.homeScenesSection(c, t) })
			// W3：概念推荐卡（discovery_card_recommend 批处理，多类卡：歌曲/标签）。
			ui.Column(c).MarginTop(34).Children(func() { s.homeDiscoveryCardsSection(c, t) })
			// 底部「风格推荐」与上方「今日为你推荐」同一套区块/卡片系统。
			s.homeStyleSection(c, t)
		})
	})
}

// dailyPage 是独立的「每日推荐」页，逐项对齐 Cloudy 1.4.2
// ui_daily.go:540-603 dailyPage：
//   - 头部：212×212 带日期的封面（dailyArt，ui_daily.go:17-40）+
//     accent 小标「每日推荐」+ 30/800「每日歌曲推荐」标题 + 真实曲目数与
//     口味说明 + 「播放全部 / 随机播放」两个胶囊按钮；
//   - 加载时头部与列表都用扫光骨架（ui_skeleton.go:trackSkeleton）；
//   - 已加载时用带封面的完整曲目行（songRow，54 高 / 40 封面）。
//
// 与 Cloudy 的差异（数据源所限）：Cloudy 头部的「历史日推」按钮在这里
// 省略——酷狗 470c938 没有对应的历史日推端点，不造数据（见
// docs/architecture/12-home-sidebar.md）。口味说明也不照抄 Cloudy 的
// 「每天 6:00 更新」，只写真实可知的「每天更新」。
func (s *Shell) dailyPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageScroll(c, 0, func() {
			loading := s.dailyState == stateLoading
			ui.Row(c).FillWidth().Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
				s.dailyArt(c, time.Now(), 212)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
					ui.Text(c, "每日推荐").FontSize(12).FontWeight(600).TextColor(t.Accent)
					ui.Text(c, "每日歌曲推荐").FontSize(30).FontWeight(800).LetterSpacing(-0.6)
					sk := pageShimmer(c)
					if loading {
						sk.text(c, 13, 1.3).Width(240)
						ui.Row(c).Gap(10).Margin(8, 0, 0, 0).Children(func() {
							sk.bone(c, 18).Size(112, 36)
							sk.bone(c, 18).Size(112, 36)
						})
						return
					}
					if s.dailyState != stateLoaded {
						// 错误 / 空 / 未接入 / 未开始：在头部给出原因与下一步，
						// 与改造前的状态文案一字不差（保留既有三态）。
						empty := "今天没有每日推荐：可点「刷新」重试，或稍后再看"
						if !s.loggedIn {
							empty = "每日推荐需要登录酷狗账号：点左下角「扫码登录」后即可查看"
						}
						stateView(c, s.dailyState, s.dailyErr, empty)
						return
					}
					ui.Text(c, fmt.Sprintf("%d 首 · 根据你的音乐口味生成，每天更新", len(s.daily))).
						FontSize(13).TextColor(t.TextMuted)
					ui.Row(c).Gap(10).Margin(8, 0, 0, 0).Children(func() {
						if pillButton(c, iconPlay, s.tr("播放全部"), t.Accent, t.AccentText).Clicked() {
							s.playRows(s.daily, 0)
						}
						if pillButton(c, iconModeShuffle, "随机播放", t.SurfaceHover, t.Text).Clicked() {
							s.playRows(shuffleRows(s.daily), 0)
						}
						if !s.selectionActiveFor(selectionScopeDaily) {
							if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
								s.beginSelection(selectionScopeDaily)
							}
						}
					})
				})
			})
			if s.dailyState == stateLoaded {
				s.dailyHistoryRow(c, t)
			}
			s.selectionToolbar(c, t, selectionScopeDaily, len(s.daily), false)
			if loading {
				cloudySkeletonRows(c, pageShimmer(c), 8)
				return
			}
			if s.dailyState != stateLoaded {
				return
			}
			playingID := s.currentSongID()
			selecting := s.selectionActiveFor(selectionScopeDaily)
			s.entryColumn(c, "daily", 2, len(s.daily), func(i int) {
				idx := i
				var pick *rowSelection
				if selecting {
					pick = &rowSelection{
						selected: s.isSelected(idx),
						onToggle: func() { s.toggleSelection(idx, len(s.daily)) },
					}
				}
				s.songRow(c, t, s.daily[i], idx, true, s.daily[i].Song.ID == playingID, func() {
					s.playRows(s.daily, idx)
				}, pick)
			})
		})
	})
}

// dailyHistoryRow 渲染每日推荐页的历史日期选择与「追加 30」入口：
// 历史日期来自 everyday_history，追加走 everyday_more。两者都未接线时整行省略。
func (s *Shell) dailyHistoryRow(c *ui.Context, t *ui.Theme) {
	if len(s.dailyDays) == 0 && s.deps.DailyMore == nil {
		return
	}
	ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		if len(s.dailyDays) > 0 {
			ui.Text(c, "历史").FontSize(12).TextColor(t.TextMuted)
			for i := range s.dailyDays {
				day := s.dailyDays[i]
				label := day.Title
				if label == "" {
					label = day.Date
				}
				if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
					s.loadHistoryDay(day)
				}
			}
		}
		if s.dailyDayLabel != "" {
			if pillButton(c, nil, "回到今天", t.Accent, t.AccentText).Clicked() {
				s.loadDaily()
			}
		}
		if s.deps.DailyMore != nil {
			label := "追加 30"
			if s.dailyMoreState == stateLoading {
				label = "追加中…"
			}
			if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
				s.appendDailyMore()
			}
		}
		if s.dailyMoreState == stateError && s.dailyMoreErr != "" {
			ui.Text(c, s.dailyMoreErr).FontSize(12).TextColor(t.TextMuted)
		}
	})
}

// shuffleRows 返回一份打乱顺序的副本，「随机播放」用它入队，不改动原切片。
func shuffleRows(rows []SearchRow) []SearchRow {
	out := append([]SearchRow(nil), rows...)
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// chartsPage 是独立的「排行榜」页，逐项对齐 Cloudy 1.4.2
// ui_pages.go:96-126 chartsPage：
//   - 官方榜单：前 4 个榜单用 chartCard（84×84 封面 + 榜单名/更新频率 +
//     前 3 首真实试听），与首页「官方榜单」同一张卡；
//   - 全部榜单：剩下的榜单用封面卡网格（GapX 20 / GapY 28），随整页滚动。
//
// 卡片宽度用首页同一条内容宽口径（homeContentWidth），不能拿窗口宽算：
// 侧栏与页边距会让最后一列越出内容区。
func (s *Shell) chartsPage(c *ui.Context) {
	t := c.Theme()
	s.ensureRankPreviews()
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
			cols := min(4, max(2, s.homeColumns(c, 260)))
			width := s.homeCardWidth(c, cols)
			ui.Grid(c).Columns(cols).GapX(20).GapY(20).Children(func() {
				for i := range official {
					s.chartCard(c, t, official[i], width, i)
				}
			})
			if len(s.ranks) > 4 {
				cloudySection(c, "全部榜单")
				rest := s.ranks[4:]
				rc := s.homeColumns(c, 150)
				rw := s.homeCardWidth(c, rc)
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
		cloudyHeadingActions(c, "我的主页", "账号资料与我的歌单", func() {
			if iconButton(c, iconPencil, "编辑资料", "编辑账号资料").Clicked() {
				s.navigate(pageSettings)
			}
			if iconButton(c, iconRefresh, "刷新", "刷新我的主页").Clicked() {
				s.loadAccount()
				s.loadLibrary()
			}
		})
		pageScroll(c, 24, func() {
			if !s.loggedIn {
				cloudyEmpty(c, "登录后查看我的主页")
				// 未登录也可用「实验性粘贴导入账号」直接以现有令牌登录。
				s.importAccountSection(c, t)
				return
			}
			// 头像 / 昵称 / 简介 / 会员徽标 / 资料事实（AccountService.Overview）。
			s.accountSection(c, t)
			// 多账号切换 / 删除（accounts 表 + 身份刷新）。
			s.accountsSection(c, t)
			// 最近播放（本机历史，复用「最近播放」页的数据）。
			s.profileRecentSection(c, t)
			// 社交关系区（关注/粉丝/好友/访客/黑名单 + 用户主页 + 私信）。
			// 放在歌单三态之前：歌单加载失败/为空不影响社交区渲染。
			s.socialSection(c, t)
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
			// 歌单概览：总数 + 分类计数 + 直达全部歌单。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("共 %d 个歌单 · 创建 %d · 收藏 %d",
					len(owned)+len(collected), len(owned), len(collected))).
					TextColor(t.TextMuted).FontSize(12.5).Grow(1)
				if pillButton(c, nil, "查看全部", t.SurfaceHover, t.Text).Clicked() {
					s.navigate(pageLibrary)
				}
			})
			s.profilePlaylistSection(c, t, "创建的歌单", owned)
			s.profilePlaylistSection(c, t, "收藏的歌单", collected)
		})
	})
}

// profileRecentSection 画个人页的最近播放（最多 6 首，点封面播放）。
func (s *Shell) profileRecentSection(c *ui.Context, t *ui.Theme) {
	if s.recentState != stateLoaded || len(s.recentRows) == 0 {
		return
	}
	rows := s.recentRows
	if len(rows) > 6 {
		rows = rows[:6]
	}
	cloudySection(c, "最近播放")
	cols := s.homeColumns(c, 150)
	width := s.homeCardWidth(c, cols)
	ui.Grid(c).Columns(cols).GapX(20).GapY(24).Children(func() {
		for i := range rows {
			i := i
			r := rows[i]
			s.contentCard(c, t, ContentCard{
				Title:    songTitle(r.Song),
				Subtitle: joinArtists(r.Song.Artists),
				CoverURL: r.Song.CoverURL,
				Width:    width,
				Cover:    CoverCard,
				OnClick:  func() { s.playRecentAt(i) },
			})
		}
	})
}

// playRecentAt 从个人页的最近播放卡片播放第 i 首。
func (s *Shell) playRecentAt(i int) {
	rows := make([]SearchRow, len(s.recentRows))
	for j, r := range s.recentRows {
		rows[j] = SearchRow{Title: songTitle(r.Song), Artists: joinArtists(r.Song.Artists), Song: r.Song}
	}
	s.playRows(rows, i)
}

// profilePlaylistSection 画个人页的一组歌单卡片。
func (s *Shell) profilePlaylistSection(c *ui.Context, t *ui.Theme, title string, rows []PlaylistRow) {
	if len(rows) == 0 {
		return
	}
	cloudySection(c, title)
	cols := s.homeColumns(c, 168)
	width := s.homeCardWidth(c, cols)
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
