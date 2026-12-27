package ui

// 新版侧栏（对照 Cloudy 1.4.2，AGPL-3.0，side_custom.go:sideList /
// ui_account.go:myPlaylists / accountRow）。
//
// 结构：
//   - 上半固定入口：为你推荐 / 每日推荐 / 私人 FM / 排行榜；搜索提交后动态
//     出现「搜索结果」，点它回到上次搜索结果（不重新搜索）。
//   - 下半两组可折叠：我的歌单（自建）/ 收藏的歌单。
//   - 最底部：头像 + 昵称，点开菜单 我的主页 / 设置 / 退出登录。
//
// 移出侧栏的旧入口（发现/歌手分类/歌单分类/导入歌单/最近播放/云盘/设置）
// 仍可从账户菜单（设置）与 Ctrl+K 命令面板到达，功能不删（见 command_palette.go）。
// MV/视频已于 2026-12-05 整体移除，是唯一不保留入口的功能。

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// sidebarTopItems 画侧栏上半的固定入口与动态「搜索结果」项。
func (s *Shell) sidebarTopItems(c *ui.Context, t *ui.Theme) {
	items := []struct {
		p     page
		label string
	}{
		{pageHome, "为你推荐"},
		{pageDaily, "每日推荐"},
		{pagePersonalFM, "私人 FM"},
		{pageCharts, "排行榜"},
		{pageFreeListen, "免费听"},
		{pageListenRank, "听歌排行"},
		{pagePlugins, "插件"},
		{pageListenTogether, "一起听"},
		{pageAudioMatch, "听歌识曲"},
	}
	for _, item := range items {
		entry := item
		s.sidebarNavRow(c, t, navIcon(entry.p), s.tr(entry.label), s.page == entry.p, func() {
			s.navigate(entry.p)
		})
	}
	// 活动插件声明的渲染页面直接进入主导航（标题由插件提供，不翻译）。
	for i := range s.pluginRenderPages {
		rp := s.pluginRenderPages[i]
		active := s.page == pagePluginView && s.pluginRenderView != nil &&
			s.pluginRenderView.PluginID == rp.PluginID && s.pluginRenderView.ID == rp.ID
		s.sidebarNavRow(c, t, iconSparkles, rp.Title, active, func() {
			s.openPluginRenderPage(rp)
		})
	}
	// 搜索提交后动态出现「搜索结果」，点它回到上次搜索结果。
	if strings.TrimSpace(s.searchKeyword) != "" {
		s.sidebarNavRow(c, t, iconSearch, s.tr("搜索结果"), s.page == pageSearch, func() {
			s.openLastSearch()
		})
	}
}

// sidebarNavRow 画一条侧栏导航行（图标 + 文字，选中 accent）。折叠态
// 只画居中的图标，文字留给无障碍标签。
func (s *Shell) sidebarNavRow(c *ui.Context, t *ui.Theme, icon *ui.SVG, label string, active bool, do func()) {
	btn := ui.ButtonBase(c).Height(36).Radius(RadiusSmall).Label(label)
	if s.sidebarCollapsed {
		btn = btn.FillWidth().Justify(ui.Center).AlignItems(ui.Center)
	} else {
		btn = btn.FillWidth().Gap(10).Padding(0, 10)
	}
	bg := ui.Transparent
	if active || btn.Hovered() {
		bg = s.pal.hover
	}
	btn = btn.Background(btn.AnimateColor("bg", bg, motionAnim(motionHover)))
	iconColor := t.TextMuted
	textColor := t.Text
	if active {
		iconColor = t.Accent
		textColor = t.Accent
	}
	btn = btn.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(iconColor)
		if s.sidebarCollapsed {
			return
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(textColor)
		ui.Spacer(c).Grow(1)
	})
	if btn.Clicked() {
		do()
	}
}

// openLastSearch 回到上一次搜索结果：把输入框对齐到上次关键词再切到搜索页；
// 结果还在就直接显示，否则用同一关键词重搜一次（不引入新的排序算法）。
func (s *Shell) openLastSearch() {
	kw := strings.TrimSpace(s.searchKeyword)
	if kw == "" {
		return
	}
	s.query = kw
	s.suggestInput = kw
	s.navigate(pageSearch)
	if s.searchState != stateLoaded || len(s.results) == 0 {
		s.doSearch()
	}
}

// splitPlaylists 把 MyPlaylists 拆成自建（owned）与收藏（collected）两组。
func (s *Shell) splitPlaylists() (owned, collected []PlaylistRow) {
	for i := range s.playlists {
		if s.playlists[i].Collected() {
			collected = append(collected, s.playlists[i])
		} else {
			owned = append(owned, s.playlists[i])
		}
	}
	return owned, collected
}

// sidebarGroups 按布局顺序画侧栏分组（主导航 / 我的歌单 / 收藏的歌单）。折叠
// 成图标条时保持旧行为（固定顺序 + 折叠歌单图标）。主导航折叠时整块不画，
// 仍可从 Ctrl+K 命令面板与账户菜单到达。
func (s *Shell) sidebarGroups(c *ui.Context, t *ui.Theme) {
	if s.sidebarCollapsed {
		s.sidebarTopItems(c, t)
		s.sidebarPlaylistGroups(c, t)
		return
	}
	for _, g := range s.sidebarGroupOrderNow() {
		switch g {
		case "nav":
			if !s.sidebarNavCollapsed {
				s.sidebarTopItems(c, t)
			}
		case "mine":
			if s.loggedIn && s.deps.MyPlaylists != nil {
				owned, _ := s.splitPlaylists()
				s.sidebarGroup(c, t, s.tr("我的歌单"), owned, &s.mineCollapsed, true)
			}
		case "saved":
			if s.loggedIn && s.deps.MyPlaylists != nil {
				_, collected := s.splitPlaylists()
				s.sidebarGroup(c, t, s.tr("收藏的歌单"), collected, &s.savedCollapsed, false)
			}
		}
	}
}

// sidebarPlaylistGroups 画「我的歌单」「收藏的歌单」两组（登录后）。
// 折叠态宽度只够图标，但入口不藏起来：直接铺出全部歌单封面，点一下直达
// 详情页（不先展开侧栏）。
func (s *Shell) sidebarPlaylistGroups(c *ui.Context, t *ui.Theme) {
	if !s.loggedIn || s.deps.MyPlaylists == nil {
		return
	}
	if s.sidebarCollapsed {
		s.sidebarCollapsedPlaylists(c, t)
		return
	}
	owned, collected := s.splitPlaylists()
	s.sidebarGroup(c, t, s.tr("我的歌单"), owned, &s.mineCollapsed, true)
	s.sidebarGroup(c, t, s.tr("收藏的歌单"), collected, &s.savedCollapsed, false)
}

// sidebarCollapsedPlaylists 在 64px 图标条里逐条列出歌单：36 高行 + 居中
// 28 封面，tooltip 与无障碍标签都是歌单名。点行直接进详情页，侧栏保持折叠；
// 自建与收藏之间用一条分隔线隔开。加载中/失败/未登录时不铺，避免图标条跳动。
func (s *Shell) sidebarCollapsedPlaylists(c *ui.Context, t *ui.Theme) {
	if s.libraryState != stateLoaded && s.libraryState != stateEmpty {
		return
	}
	owned, collected := s.splitPlaylists()
	if len(owned) == 0 && len(collected) == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(4).MarginTop(8).Children(func() {
		for i := range owned {
			s.sidebarCollapsedPlaylistRow(c, t, owned[i])
		}
		if len(owned) > 0 && len(collected) > 0 {
			ui.Divider(c).Margin(4, 8)
		}
		for i := range collected {
			s.sidebarCollapsedPlaylistRow(c, t, collected[i])
		}
	})
}

// sidebarCollapsedPlaylistRow 是折叠态的一条歌单行：与导航行同宽高、同一
// 竖轴（内容居中到 x=32），当前打开的歌单高亮并给封面描 accent 边。
func (s *Shell) sidebarCollapsedPlaylistRow(c *ui.Context, t *ui.Theme, row PlaylistRow) {
	active := s.page == pagePlaylist && s.detailRow.CloudListID == row.CloudListID
	btn := ui.ButtonBase(c).FillWidth().Height(36).Justify(ui.Center).
		AlignItems(ui.Center).Radius(RadiusSmall).Label(row.Title)
	bg := ui.Transparent
	if active || btn.Hovered() {
		bg = s.pal.hover
	}
	btn = btn.Background(btn.AnimateColor("bg", bg, motionAnim(motionHover)))
	btn = btn.Tooltip(row.Title)
	btn = btn.Children(func() {
		cover := s.coverElem(c, row.CoverURL, 26, 26, CoverMedia)
		if active {
			// Border 原地修改节点并返回同一个 Element，无需重新赋值。
			cover.Border(2, t.Accent)
		}
	})
	if btn.Clicked() {
		s.openPlaylist(row)
	}
}

// sidebarToolButton 是歌单组标题右侧的小图标按钮：24 命中区、14 图标。
// 比导航区的图标按钮小一号，200 宽时不会把组标题挤成两行。
func (s *Shell) sidebarToolButton(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	b := ui.ButtonBase(c).Size(24, 24).Center().Radius(999).Label(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = s.pal.hover
	}
	b = b.Background(b.AnimateColor("bg", bg, motionAnim(motionHover)))
	b = b.Tooltip(tip)
	return b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(c.Theme().TextMuted)
	})
}

// sidebarGroup 画一组可折叠歌单：标题行（点击折叠/展开）+ 自建组的
// 刷新/导入/新建工具栏 + 歌单行。加载/失败/空各给一句提示。
func (s *Shell) sidebarGroup(c *ui.Context, t *ui.Theme, title string, rows []PlaylistRow, collapsed *bool, mine bool) {
	ui.Column(c).FillWidth().Gap(4).MarginTop(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(2).Children(func() {
			toggle := ui.ButtonBase(c).Grow(1).Height(28).Padding(0, 10).Gap(6).
				Radius(RadiusSmall).AlignItems(ui.Center).Label(title)
			tgBG := ui.Transparent
			if toggle.Hovered() {
				tgBG = t.Surface
			}
			toggle = toggle.Background(toggle.AnimateColor("bg", tgBG, motionAnim(motionHover)))
			toggle = toggle.Children(func() {
				ui.Text(c, title).TextColor(t.TextMuted).FontSize(11.5).FontWeight(600).
					SingleLine()
				ui.Spacer(c).Grow(1)
				turn := float32(0)
				if *collapsed {
					turn = -90
				}
				ui.Icon(c, iconChevronDown).Size(12, 12).TextColor(t.TextMuted).
					Rotate(toggle.AnimateTo("turn", turn, motionAnim(motionHover)))
			})
			if toggle.Clicked() {
				*collapsed = !*collapsed
				return
			}
			if mine {
				if s.sidebarToolButton(c, iconRefresh, "刷新歌单", "刷新歌单").Clicked() {
					s.loadLibrary()
				}
				if s.sidebarToolButton(c, iconImport, "导入外部歌单", "导入外部歌单").Clicked() {
					s.importDialogOpen = true
				}
				if s.sidebarToolButton(c, iconPlus, "新建空歌单", "新建空歌单").Clicked() {
					s.beginCreatePlaylist()
				}
			}
		})
		if *collapsed {
			return
		}
		switch s.libraryState {
		case stateLoading:
			ui.Text(c, "加载中…").TextColor(t.TextMuted).FontSize(CaptionSize).Padding(0, 8)
			return
		case stateError:
			ui.Text(c, "歌单加载失败").TextColor(t.TextMuted).FontSize(CaptionSize).Padding(0, 8)
			return
		case stateUnavailable:
			return
		}
		if len(rows) == 0 {
			msg := "暂无歌单"
			if !mine {
				msg = "暂无收藏"
			}
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize).Padding(0, 8)
			return
		}
		for i := range rows {
			row := rows[i]
			s.sidebarPlaylistRow(c, t, row)
		}
	})
}

// sidebarPlaylistRow 画一条侧栏歌单行；当前打开的详情页对应行高亮。
// 与上方导航行同一套尺寸/圆角/选中态（36 高、10 内距、8 圆角、17 图标、
// 13.5/500 文字、hover 底色 + accent 文字），视觉上是导航区的一部分。
func (s *Shell) sidebarPlaylistRow(c *ui.Context, t *ui.Theme, row PlaylistRow) {
	active := s.page == pagePlaylist && s.detailRow.CloudListID == row.CloudListID
	btn := ui.ButtonBase(c).FillWidth().Height(36).Padding(0, 10).Gap(10).
		Radius(RadiusSmall).Label(row.Title)
	bg := ui.Transparent
	if active || btn.Hovered() {
		bg = s.pal.hover
	}
	btn = btn.Background(btn.AnimateColor("bg", bg, motionAnim(motionHover)))
	iconColor := t.TextMuted
	textColor := t.Text
	if active {
		iconColor = t.Accent
		textColor = t.Accent
	}
	btn = btn.Children(func() {
		ui.Icon(c, iconNote).Size(17, 17).TextColor(iconColor)
		ui.Text(c, row.Title).FontSize(13.5).FontWeight(500).TextColor(textColor).MaxLines(1)
		ui.Spacer(c).Grow(1)
	})
	if btn.Clicked() {
		s.openPlaylist(row)
	}
}

// sidebarAccount 画侧栏最底部的账号区：登录后是头像+昵称（点开菜单 我的主页/
// 设置/退出登录），未登录时是扫码登录。
func (s *Shell) sidebarAccount(c *ui.Context, t *ui.Theme) {
	if !s.loggedIn {
		if primaryButton(c, s.tr("扫码登录")).Clicked() {
			s.openLogin()
		}
		ui.Text(c, s.tr("未登录：可浏览首页与排行榜，歌单与每日推荐需登录")).
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		return
	}
	name := s.accountDisplayName()
	var avatar *ui.Bitmap
	if url := s.accountAvatarURL(); url != "" {
		// 与「我的主页」/封面共用缓存：未命中只起一次后台下载，不阻塞本帧。
		s.covers.request(url)
		avatar = s.covers.get(url)
	}
	btn := ui.ButtonBase(c).FillWidth().Height(40).Padding(0, 8).Gap(10).
		Radius(RadiusSmall).AlignItems(ui.Center).Justify(ui.Start).Label(s.tr("账号菜单"))
	if s.sidebarCollapsed {
		btn = btn.Padding(0).Gap(0).Justify(ui.Center)
	}
	bg := ui.Transparent
	if btn.Hovered() {
		bg = s.pal.hover
	}
	btn = btn.Background(btn.AnimateColor("bg", bg, motionAnim(motionHover)))
	btn = btn.Children(func() {
		ui.Avatar(c, name, avatar)
		if s.sidebarCollapsed {
			return
		}
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, name).FontSize(BodySize).MaxLines(1)
			ui.Text(c, s.tr("已登录")).TextColor(t.TextMuted).FontSize(CaptionSize)
		})
		ui.Icon(c, iconChevronUp).Size(14, 14).TextColor(t.TextMuted)
	})
	if btn.Clicked() {
		b := btn.Bounds()
		s.openCloudyMenu(b.X, b.Y+b.H+4, []cloudyMenuItem{
			{Label: s.tr("我的主页"), Icon: iconUser, Do: func() { s.navigate(pageProfile) }},
			{Label: s.tr("任务中心"), Icon: iconTasks, Do: func() { s.navigate(pageTasks) }},
			{Label: s.tr("设置"), Icon: iconSettings, Do: func() { s.navigate(pageSettings) }},
			{Label: s.tr("退出登录"), Icon: iconClose, Danger: true, Do: func() { s.logout() }},
		})
	}
}
