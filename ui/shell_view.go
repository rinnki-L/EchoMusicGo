package ui

import (
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/internal/diag"
)

func (s *Shell) View(c *ui.Context) {
	// 帧内 panic 落成本地崩溃记录（脱敏、0600），随后原样重 panic 不吞掉。
	defer diag.RecoverFrame()
	// 无真实窗口时（Tester/默认 Update），后台回调在这里的帧线程上落地：
	// 与 win.Update 把回调排到主线程同构，后台 goroutine 不碰 Shell 字段。
	defer s.updateGate.frame()()
	if s.covers != nil {
		// 首帧后释放封面位图的 CPU 像素，只保留已上传的纹理（见 cover.go）。
		s.covers.releaseReady()
	}
	motionViewActive = true
	defer func() { motionViewActive = false }()
	// 离开列表所属页面时退出多选，避免旧下标落到新列表。
	s.syncSelectionScope()
	// 每帧重建时挂上 Cloudy 主题：MyGo 每次构建前会把主题重置为系统
	// 外观，所以不能只在首次进入时设；dark 读的就是系统外观。
	s.pal = s.applyTheme(c)
	s.ensureThemeBackground()
	s.ensurePluginContribs()
	s.npMorphInit()
	// 背景氛围跟当前播放封面走：每帧只查缓存（主色在封面解码时已算好）。
	s.atmoColor, s.atmoOn = s.coverAtmosphere()
	s.syncQueueCurrent()
	s.syncPlayMode()
	// 播放页（照片墙皮肤/进度高潮标记）需要当前曲目的长尾数据；按 song key 惰性加载。
	if s.npOpen && s.hasPlaying {
		s.ensureSongExtrasForSong(s.nowPlaying)
	}
	s.registerShortcuts(c)
	if s.lyricsOpen {
		s.ensureLyrics()
	}
	if s.page == pageHome || s.page == pageDaily || s.page == pageCharts {
		s.ensureDiscovery()
	}
	// 侧栏账号区在任意页都要显示真实头像：登录后统一拉一次账号资料
	// （ensureAccount 自带 stateIdle 守卫，不会每帧发请求）。
	if s.loggedIn {
		s.ensureAccount()
	}
	if s.page == pageProfile {
		s.ensureLibrary()
		s.ensureRecent()
		s.ensureSocial()
	}
	if s.page == pageLibrary {
		s.ensureLibrary()
	}
	if s.page == pageSearch {
		s.ensureSearch()
	}
	if s.page == pageRecent {
		s.ensureRecent()
		if s.recentTab == 1 {
			s.ensureCloudHistory()
		}
	}
	if s.page == pageStats {
		s.ensureStats()
	}
	if s.page == pageFavorites {
		s.ensureFavorites()
	}
	if s.page == pageListenRank {
		s.ensureListenRank()
	}
	if s.page == pageListenTogether {
		s.ensureListenTogether()
	}
	if s.page == pageAudioMatch {
		s.ensureAudioMatch()
	}
	if s.page == pagePurchased {
		s.ensurePurchased()
	}
	if s.page == pagePersonalFM {
		s.ensurePersonalFM()
	}
	if s.page == pageCloud {
		s.ensureCloud()
	}
	if s.page == pageArtists {
		s.ensureArtistDirectory()
	}
	if s.page == pageEffects {
		s.ensureEffects()
	}
	if s.page == pageSongInfo {
		s.ensureSongInfo()
	}
	// Cloudy 的壳：侧栏从窗口顶一直到脚，主区在右侧（标题栏 + 页面 +
	// 浮动播放栏）。这样顶部条只压在内容区上，不会横穿侧栏。
	// 自定义背景画在最底层，壳的表面色在背景存在时半透明。
	ui.Box(c).Fill().Children(func() {
		s.themeBackground(c)
		ui.Row(c).Fill().Children(func() {
			s.sidebar(c)
			ui.Column(c).Fill().Grow(1).Children(func() {
				s.titleBar(c)
				ui.Box(c).Fill().Grow(1).Children(func() {
					s.contentArea(c)
					s.playerBar(c)
				})
			})
		})
	})

	// Now Playing 全屏层压在主界面上，队列/歌词抽屉再压在它上面。
	s.nowPlayingView(c)
	if s.queueOpen {
		s.queueDrawer(c)
	}
	if s.lyricsOpen {
		s.lyricsPanel(c)
	}
	// 社交关系：用户主页浮层与私信抽屉（在页面/抽屉之上，菜单之下）。
	s.socialUserOverlay(c)
	s.socialChatDrawer(c)
	// 菜单压在页面/抽屉上，但在登录与歌单对话框之下；对话框打开时收起菜单。
	if s.menu.open && s.dialogActive() {
		s.menu.open = false
	}
	s.cloudyMenu(c)
	if s.playerMenuOpen && s.dialogActive() {
		s.playerMenuOpen = false
	}
	s.playerMoreMenu(c)
	s.castPanel(c)
	if s.loginOpen {
		s.loginOverlay(c)
	}
	// SSA 安全验证浮层压在登录遮罩之上；验证期间吞掉登录页点击。
	if s.verifyOpen {
		s.loginVerifyOverlay(c)
	}
	// 歌单模态对话框（新建/重命名/删除/导入/排序）：无激活时为空操作。
	s.playlistDialogs(c)
	// 多选批量动作的二次确认/歌单选择弹窗。
	s.selectionDialogs(c)
	// 云盘上传对话框（W5，真实 BSS 五阶段）。
	s.cloudUploadDialog(c)
	s.fontPicker(c)
	s.accentPicker(c)
	s.lyricSourceDialog(c)
	s.commandPalette(c)
	s.closePrompt(c)
	s.authExpiredDialog(c)
	s.userAgreementDialog(c)
	s.cloudyToasts(c)
}

// navigate 切页；发现/我的首次进入时异步加载，已加载的页面保留状态。
// 返回首页时 discoveryStarted 已置位，不会重新拉取各区块。
// 侧栏切页视为新的起点，返回栈一并清空。
func (s *Shell) navigate(p page) {
	s.back = nil
	s.forward = nil
	s.switchPage(p)
}

// switchPage 只切页与触发懒加载，不动返回栈：goBack 弹栈后用它，
// 免得把栈里还该保留的层级一起清掉。
func (s *Shell) switchPage(p page) {
	prev := s.page
	s.page = p
	if prev == pageMV && p != pageMV {
		// 离开 MV 页释放视频解码器与音频输出，清掉飞过的弹幕。
		s.closeMVPlayer()
		s.barrageClearFlights()
		s.barragePanel = false
	}
	s.resetCardEntrance()
	s.notice = ""
	switch p {
	case pageHome, pageDaily, pageCharts:
		s.ensureDiscovery()
	case pageProfile:
		s.ensureLibrary()
	case pageLibrary:
		s.ensureLibrary()
	case pageSearch:
		s.ensureSearch()
	case pageRecent:
		// 每次进入最近播放都重新读一次：别的页面播放后历史会增长。
		s.loadRecent()
		if s.recentTab == 1 {
			s.loadCloudHistory("", false)
		}
	case pageStats:
		// 每次进入统计页都重读：别的页面播放后次数/时长会变。
		s.loadStats()
	case pageFavorites:
		// 每次进入都重读：收藏歌单可能在别处被改。
		s.loadFavorites()
	case pageCloud:
		// 云盘首屏由 ensureCloud 按需加载（未登录时先给登录引导）。
		s.ensureCloud()
	case pageArtists:
		s.ensureArtistDirectory()
	case pagePlaylistTags:
		s.ensurePlaylistTags()
	case pageListenRank:
		s.ensureListenRank()
	case pagePlugins:
		s.ensurePlugins()
	case pagePluginView:
		s.ensurePluginContribs()
	case pageEffects:
		s.ensureEffects()
	case pageListenTogether:
		s.ensureListenTogether()
	case pagePurchased:
		s.ensurePurchased()
	case pageFreeListen:
		s.ensureFreeListen()
	}
}

// navActive 报告侧栏项是否应高亮：歌单详情挂在「我的」下，
// 曲目详情按打开它的来源页归属。
func (s *Shell) navActive(p page) bool {
	if s.page == p {
		return true
	}
	switch p {
	case pageLibrary:
		return s.page == pagePlaylist
	case pageSearch:
		// 专辑/歌手/曲目详情多从搜索结果进入，挂在「搜索」下。
		return s.page == pageAlbum || s.page == pageArtist ||
			s.page == pageTracks && s.tracksFrom == pageSearch
	}
	// 曲目详情没有写死的归属：按打开它的来源页高亮，其余默认落回首页。
	if s.page == pageTracks {
		return s.tracksFrom == p || s.tracksFrom == 0 && p == pageHome
	}
	return false
}

// sidebarWidthNow 是本帧侧栏宽度：折叠时 64，否则拖动值或默认 232。
func (s *Shell) sidebarWidthNow() float32 {
	if s.sidebarCollapsed {
		return 64
	}
	if s.sidebarWidth <= 0 {
		return 232
	}
	return s.sidebarWidth
}

// clampSidebarWidth 把拖动宽度收敛到 [200, 380]（Cloudy sidebar_size.go）。
func clampSidebarWidth(w float32) float32 {
	if w <= 0 {
		return 0
	}
	return min(380, max(200, w))
}

func (s *Shell) sidebar(c *ui.Context) {
	t := c.Theme()
	// 侧栏要在任意页都列出「我的歌单」，故登录后在首次渲染时预加载一次
	// （不必先进「我的」页）。libraryState 离开 idle 后不再重复触发。
	if s.loggedIn && s.deps.MyPlaylists != nil && s.libraryState == stateIdle {
		s.loadLibrary()
	}
	width := s.sidebarWidthNow()
	// 窄窗时给内容区留至少 600（Cloudy sidebar_size.go 的 pageMin）。
	if !s.sidebarCollapsed {
		winW, _ := c.Size()
		if winW > 0 {
			most := max(float32(200), min(float32(380), winW-600))
			width = min(width, most)
		}
	}
	// 折叠态只留图标：内边距收紧到 8，让 40px 头像与 36px 导航行在
	// 64px 宽内居中，不被裁切。
	pad := float32(14)
	if s.sidebarCollapsed {
		pad = 8
	}
	sidebar := ui.Column(c).Key("sidebar").Width(width).FillHeight().Padding(pad).Gap(6)
	// 切歌/切页时底色（随封面强调色变化）700ms 渐变，不硬切。
	sideBg := s.pal.sidebar
	if motionEnabled {
		sideBg = sidebar.AnimateColor("bg", s.pal.sidebar,
			ui.Animation{Duration: 700 * time.Millisecond, Ease: ui.EaseInOut})
	}
	sidebar.Background(s.themeSurface(sideBg)).DragWindow()
	sidebar.Children(func() {
		// 顶部不设品牌区：搜索框与折叠按钮同一行，和下方导航行共用
		// 14px 侧边距与 6px 行距，视觉起点与内容区标题栏对齐。
		if s.sidebarCollapsed {
			// 图标条里所有入口共用一条竖轴：32px 图标按钮在 48 宽内居中，
			// 与下方导航行、账号头像的中心对齐。
			ui.Column(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
				// 折叠态保留搜索入口：点放大镜展开侧栏并把焦点交给搜索框。
				if iconButton(c, iconSearch, "搜索", "展开并搜索").Clicked() {
					s.sidebarCollapsed = false
					s.focusSidebarSearch = true
				}
				if iconButton(c, iconForward, "展开侧栏", "展开侧栏").Clicked() {
					s.sidebarCollapsed = false
				}
			})
		} else {
			suggestOpen := false
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				// Cloudy 的全局搜索在侧栏顶部；提交后切到搜索页，沿用原来的
				// 搜索/历史/联想逻辑。提交后侧栏会出现动态「搜索结果」项。
				field := ui.SearchField(c.Key("sidebarSearch"), &s.query).
					Label(s.tr("全局搜索")).Placeholder(s.tr("搜索歌曲")).Grow(1)
				if s.focusSidebarSearch {
					field = field.AutoFocus()
					s.focusSidebarSearch = false
				}
				if field.Submitted() {
					s.navigate(pageSearch)
					s.doSearch()
				}
				// 在侧栏搜索框里打字时，就地给出搜索建议（搜索页自己另有一套）。
				if strings.TrimSpace(s.query) != "" && !s.searchCommitted && s.page != pageSearch {
					suggestOpen = true
					s.syncSuggestions(c)
				}
				if iconButton(c, iconBack, "折叠侧栏", "折叠侧栏").Clicked() {
					s.sidebarCollapsed = true
				}
			})
			if suggestOpen {
				s.sidebarSuggestions(c, t)
			}
		}
		ui.Divider(c)

		// 导航区可滚动：上半是五个固定入口（为你推荐/每日推荐/私人 FM/
		// 排行榜 + 动态搜索结果），下半是「我的歌单」「收藏的歌单」两组，
		// 底部账号区固定不被挤出（对照 Cloudy side_custom.go:sideList）。
		ui.Box(c).FillWidth().Grow(1).Clip().Children(func() {
			ui.Scroll(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().
				TrackScroll(&s.navScroll).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					s.sidebarGroups(c, t)
				})
			})
			// 有溢出时才出现上下边缘渐隐（Cloudy ui_main.go:518）。
			if s.navScroll.MaxY > 0 {
				top := scrollFadeAmount(s.navScroll.Y, 0, 16)
				bottom := scrollFadeAmount(s.navScroll.MaxY-s.navScroll.Y, 0, 16)
				if top > 0 {
					scrollEdge(c, sideBg, false).Opacity(top)
				}
				if bottom > 0 {
					scrollEdge(c, sideBg, true).Opacity(bottom)
				}
			}
		})

		ui.Divider(c)
		s.sidebarAccount(c, t)

		// Cloudy sidebarResizer：右缘 6px 可拖宽，双击复位。
		if !s.sidebarCollapsed {
			edge := ui.Box(c.Key("sidebar-edge")).Absolute().Right(0).Top(0).Bottom(0).Width(6).
				Cursor(ui.CursorResizeEW).Label("调整侧边栏宽度")
			if edge.DoubleClicked() {
				s.sidebarWidth = 0
				s.saveSidebarWidth()
				return
			}
			if dx, _, ok := edge.Dragged(); ok && dx != 0 {
				s.sidebarWidth = clampSidebarWidth(s.sidebarWidthNow() + dx)
				s.sideDragging = true
			} else if s.sideDragging {
				s.sideDragging = false
				s.saveSidebarWidth()
			}
			if edge.Hovered() {
				edge.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(ui.Rect{X: r.X + r.W/2 - 1, Y: r.Y, W: 2, H: r.H}, c.Theme().Accent.Alpha(0.5), 1)
				})
			}
		}
	})
}

// saveSidebarWidth 落盘拖宽结果；nil deps 时只在本次运行生效。
func (s *Shell) saveSidebarWidth() {
	save := s.deps.SaveSidebarWidth
	if save == nil {
		return
	}
	if err := save(int(s.sidebarWidth)); err != nil {
		log.Printf("ui: 保存侧栏宽度失败: %v", err)
	}
}

func (s *Shell) contentArea(c *ui.Context) {
	// 内容区是浮在 shell 底上的主面板：上游 main #29292b + cardRadius 10，
	// 左右留白 32（Theme.qml:92/99）。
	// Cloudy 的主区是平铺的页面底色；播放栏浮在底部，所以内容给
	// 84+12 的底部留白，滚动内容可以从它下面经过。
	panel := ui.Box(c).Key("content-panel").Fill().Grow(1)
	// 切歌/切页时内容区底色跟着强调色 700ms 渐变。
	bg := s.pal.bg
	if motionEnabled {
		bg = panel.AnimateColor("bg", s.pal.bg,
			ui.Animation{Duration: 700 * time.Millisecond, Ease: ui.EaseInOut})
	}
	panel.Background(s.themeSurface(bg))
	panel.Padding(20, PageInset, 84+12, PageInset).Gap(10).Children(func() {
		// 切页：新页按方向推入，旧页按反方向离场，340ms 同时进行。
		frame := s.pageSlideMotion(c)
		if frame.exiting {
			exit := ui.Box(c).Key("page-exit").Absolute().Left(PageInset).Top(20).
				Right(PageInset).Bottom(84+12).Opacity(frame.oldOpacity).
				Translate(frame.exitX, frame.exitY).Clip().IgnoreInput(true)
			exit.Children(func() {
				savedView := motionViewActive
				motionViewActive = false
				pageExitBuilding = true
				s.pageContent(c, frame.prev)
				pageExitBuilding = false
				motionViewActive = savedView
			})
		}
		host := ui.Box(c).Key("page-motion").Fill().Grow(1).Opacity(frame.newOpacity)
		if frame.dx != 0 || frame.dy != 0 {
			host = host.Translate(frame.dx, frame.dy)
		}
		host.Children(func() {
			s.pageContent(c, s.page)
		})
	})
}

// pageContent 按 page 画页面内容；切页退场时旧页也用它重建一帧。
func (s *Shell) pageContent(c *ui.Context, p page) {
	switch p {
	case pageHome:
		s.homePage(c)
	case pageDaily:
		s.dailyPage(c)
	case pageCharts:
		s.chartsPage(c)
	case pageProfile:
		s.profilePage(c)
	case pageSearch:
		s.searchPage(c)
	case pageLibrary:
		s.libraryPage(c)
	case pagePlaylist:
		s.playlistPage(c)
	case pageTracks:
		s.tracksPage(c)
	case pageRecent:
		s.recentPage(c)
	case pageStats:
		s.statsPage(c)
	case pageFavorites:
		s.favoritesPage(c)
	case pageAlbum:
		s.albumPage(c)
	case pageArtist:
		s.artistPage(c)
	case pageSettings:
		s.settingsPage(c)
	case pagePersonalFM:
		s.personalFMPage(c)
	case pageCloud:
		s.cloudPage(c)
	case pageArtists:
		s.artistDirectoryPage(c)
	case pageSongInfo:
		s.songInfoPage(c)
	case pagePlaylistTags:
		s.playlistTagsPage(c)
	case pageImportPlaylist:
		s.importPlaylistPage(c)
	case pageMV:
		s.mvPage(c)
	case pageListenRank:
		s.listenRankPage(c)
	case pageTasks:
		s.tasksPage(c)
	case pagePlugins:
		s.pluginsPage(c)
	case pagePluginView:
		s.pluginRenderPageView(c)
	case pageEffects:
		s.effectsPage(c)
	case pageListenTogether:
		s.listenTogetherPage(c)
	case pageAudioMatch:
		s.audioMatchPage(c)
	case pagePurchased:
		s.purchasedPage(c)
	case pageFreeListen:
		s.freeListenPage(c)
	}
}

// refresh 在 UI 线程之外的状态变更后请求重绘。
func (s *Shell) refresh() { s.update(func() {}) }

// ensureDiscovery 只在第一次进入首页/每日推荐/排行榜时触发加载。
func (s *Shell) ensureDiscovery() {
	if s.discoveryStarted {
		return
	}
	s.discoveryStarted = true
	s.reloadDiscovery()
}

// reloadDiscovery 并发刷新榜单/每日推荐/推荐歌单/新歌/新碟/为你推荐/风格推荐/编辑精选，
// 各自带请求代号。八个区块互相独立：任一失败只影响自己，不影响其它区块的加载与显示。
func (s *Shell) reloadDiscovery() {
	s.loadRanks()
	s.loadDaily()
	s.loadTopPlaylists()
	s.loadNewSongs()
	s.loadNewAlbums()
	s.loadHomeRecommendations()
	// 刷新沿用当前标签选择（上游 retry(Style) 同样带回 m_selectedTags）；
	// 首次进入时列表为空，请求的就是服务端默认推荐。
	s.loadStyleRecommendations(s.styleTagIDs())
	s.loadEditorPlaylists()
}

func (s *Shell) ensureLibrary() {
	if s.libraryState == stateIdle {
		s.loadLibrary()
	}
	s.ensureAccount()
	s.ensureAsset()
}

// --- 小工具 ---
