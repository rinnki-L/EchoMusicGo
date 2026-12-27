package ui

// Ctrl+K 命令面板：一个居中的 Cloudy 玻璃面板，输入即筛掉无关命令，
// 回车执行选中的一条。命令全部来自现有导航/播放动作，不引入新后端能力。
// 取自 Cloudy 的「一处入口找所有动作」思路（ui_shortcuts.go / ui_pane.go）。

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type commandItem struct {
	label, hint string
	icon        *ui.SVG
	run         func()
}

// commands 是面板的全部命令；顺序即无输入时的展示顺序。标签与提示
// 都经过当前语言表，未收录的命令保持中文。
func (s *Shell) commands() []commandItem {
	items := []commandItem{
		{label: "为你推荐", hint: "首页：每日推荐与榜单", icon: iconHome, run: func() { s.navigate(pageHome) }},
		{label: "每日推荐", hint: "根据口味每日更新", icon: iconCalendar, run: func() { s.navigate(pageDaily) }},
		{label: "排行榜", hint: "官方榜单与全部榜单", icon: iconCharts, run: func() { s.navigate(pageCharts) }},
		{label: "我的主页", hint: "账号资料与我的歌单", icon: iconUser, run: func() { s.navigate(pageProfile) }},
		{label: "我喜爱的音乐", hint: "默认收藏歌单", icon: iconNote, run: func() { s.navigate(pageFavorites) }},
		{label: "已购音乐", hint: "已购买的单曲与专辑", icon: iconBag, run: s.openPurchased},
		{label: "听歌统计", hint: "本周与全部的播放次数、榜单", icon: iconCharts, run: func() { s.navigate(pageStats) }},
		{label: "听歌排行", hint: "本周/全部排行与云历史", icon: iconCharts, run: func() { s.navigate(pageListenRank) }},
		{label: "一起听", hint: "创建或加入房间，同步听歌与聊天", icon: iconUser, run: func() { s.navigate(pageListenTogether) }},
		{label: "听歌识曲", hint: "录入一段声音识别歌曲", icon: iconMic, run: func() { s.navigate(pageAudioMatch) }},
		{label: "搜索", hint: "搜索歌曲、歌手与专辑", icon: iconSearch, run: func() { s.navigate(pageSearch) }},
		{label: "歌手分类", hint: "按性别与曲风浏览", icon: iconArtists, run: func() { s.navigate(pageArtists) }},
		{label: "私人 FM", hint: "连续推荐", icon: iconFM, run: func() { s.navigate(pagePersonalFM) }},
		{label: "我的歌单", hint: "自建与收藏", icon: iconLibrary, run: func() { s.navigate(pageLibrary) }},
		{label: "歌单分类", hint: "按标签浏览", icon: iconTag, run: func() { s.navigate(pagePlaylistTags) }},
		{label: "导入歌单", hint: "从分享链接导入", icon: iconImport, run: func() { s.navigate(pageImportPlaylist) }},
		{label: "打开剪贴板分享", hint: "从剪贴板里的分享链接打开专辑/歌手", icon: iconShare, run: s.openShareFromClipboard},
		{label: "最近播放", hint: "本机与云端历史", icon: iconRecent, run: func() { s.navigate(pageRecent) }},
		{label: "云盘", hint: "音乐云盘", icon: iconCloud, run: func() { s.navigate(pageCloud) }},
		{label: "任务中心", hint: "后台任务进度、重试与取消", icon: iconTasks, run: func() { s.navigate(pageTasks) }},
		{label: "插件", hint: "安装、启停与授权插件", icon: iconSparkles, run: func() { s.navigate(pagePlugins) }},
		{label: "音效广场", hint: "歌手音效 / 耳机专属 / 音效市场", icon: iconHeadset, run: func() { s.navigate(pageEffects) }},
		{label: "设置", hint: "外观、播放与账号", icon: iconSettings, run: func() { s.navigate(pageSettings) }},
		{label: "播放 / 暂停", hint: "控制当前播放", icon: iconPlay, run: s.togglePlay},
		{label: "下一首", hint: "队列切歌", icon: iconNext, run: s.nextSong},
		{label: "上一首", hint: "队列切歌", icon: iconPrev, run: s.prevSong},
		{label: "歌词面板", hint: "打开或收起歌词", icon: iconLyrics, run: s.toggleLyrics},
		{label: "切换播放模式", hint: "顺序 / 循环 / 单曲 / 随机", icon: iconModeLoop, run: s.cyclePlayMode},
	}
	for i := range items {
		items[i].label = s.tr(items[i].label)
		items[i].hint = s.tr(items[i].hint)
	}
	// 活动插件的声明式页面也进命令面板（与侧栏同一入口）。
	for i := range s.pluginRenderPages {
		rp := s.pluginRenderPages[i]
		items = append(items, commandItem{
			label: rp.Title,
			hint:  "插件页面 · " + rp.PluginName,
			icon:  iconSparkles,
			run:   func() { s.openPluginRenderPage(rp) },
		})
	}
	return items
}

// filteredCommands 按输入过滤；空输入返回全部。
func (s *Shell) filteredCommands() []commandItem {
	q := strings.ToLower(strings.TrimSpace(s.cmdQuery))
	if q == "" {
		return s.commands()
	}
	var out []commandItem
	for _, it := range s.commands() {
		if strings.Contains(strings.ToLower(it.label), q) || strings.Contains(strings.ToLower(it.hint), q) {
			out = append(out, it)
		}
	}
	return out
}

func (s *Shell) openCommandPalette() {
	s.cmdOpen = true
	s.cmdQuery = ""
	s.cmdSelected = 0
	s.refresh()
}

func (s *Shell) closeCommandPalette() {
	if s.cmdOpen {
		s.cmdOpen = false
		s.refresh()
	}
}

// runCommand 执行当前选中的命令并关闭面板。
func (s *Shell) runCommand(items []commandItem) {
	if s.cmdSelected < 0 || s.cmdSelected >= len(items) {
		return
	}
	it := items[s.cmdSelected]
	s.cmdOpen = false
	s.refresh()
	if it.run != nil {
		it.run()
	}
}

func (s *Shell) commandPalette(c *ui.Context) {
	if !s.cmdOpen {
		return
	}
	w, h := c.Size()
	items := s.filteredCommands()
	if s.cmdSelected >= len(items) {
		s.cmdSelected = len(items) - 1
	}
	if s.cmdSelected < 0 {
		s.cmdSelected = 0
	}
	ink := s.inkOn(false)
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.32)).OnClick(func() { s.closeCommandPalette() })
		width := min(float32(540), w-48)
		height := min(float32(460), h-96)
		panel := ui.Column(c).Absolute().Left((w - width) / 2).Top((h - height) / 2).
			Width(width).Height(height).Padding(14).Gap(10)
		s.pane(panel, DialogRadius, false).Children(func() {
			field := ui.SearchField(c.Key("cmd-query"), &s.cmdQuery).
				Label(s.tr("搜索命令")).Placeholder(s.tr("输入命令名…")).FillWidth()
			if field.Changed() {
				s.cmdSelected = 0
			}
			if field.Submitted() {
				s.runCommand(items)
			}
			ui.Box(c).FillWidth().Grow(1).Clip().Children(func() {
				ui.Scroll(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for i, it := range items {
							selected := i == s.cmdSelected
							row := ui.ButtonBase(c).FillWidth().Height(46).
								Padding(0, 12).Gap(12).Radius(CardRadius).
								AlignItems(ui.Center).Label(it.label)
							if selected {
								row = row.Background(s.pal.hover)
							} else if row.Hovered() {
								row = row.Background(s.pal.hover.Alpha(0.6))
							}
							row = row.TextColor(ink.text)
							row.Children(func() {
								if it.icon != nil {
									ui.Icon(c, it.icon).Size(18, 18).TextColor(c.Theme().Accent)
								}
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Text(c, it.label).FontSize(13.5).FontWeight(500)
									ui.Text(c, it.hint).FontSize(11.5).TextColor(ink.muted)
								})
							})
							if row.Clicked() {
								s.cmdSelected = i
								s.runCommand(items)
							}
						}
						if len(items) == 0 {
							cloudyEmpty(c, "没有匹配的命令")
						}
					})
				})
			})
			ui.Text(c, "↑↓ 选择 · Enter 执行 · Esc 关闭").
				FontSize(11.5).TextColor(ink.faint).AlignSelf(ui.Center)
		})
	})
}
