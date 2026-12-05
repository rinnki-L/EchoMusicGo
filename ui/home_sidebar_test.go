package ui

// 新版首页 / 侧栏 / 每日推荐 / 排行榜 / 我的主页 的行为测试。
//
// 覆盖（对照验收要求）：
//   - 侧栏五项：为你推荐 / 每日推荐 / 私人 FM / 排行榜（+ 搜索提交后的动态
//     「搜索结果」项，点它回到上次搜索结果）。
//   - 歌单两组拆分：我的歌单（自建）/ 收藏的歌单，可折叠。
//   - 账户菜单三项：我的主页 / 设置 / 退出登录。
//   - 每日推荐 / 排行榜 / 我的主页 三态（加载 / 空 / 错误 / 未接线 / 已加载）。

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
)

// TestSidebarTopItemsNavigate 覆盖侧栏上半五个固定入口的跳转。
func TestSidebarTopItemsNavigate(t *testing.T) {
	steps := []struct {
		label string
		want  page
	}{
		{"为你推荐", pageHome},
		{"每日推荐", pageDaily},
		{"私人 FM", pagePersonalFM},
		{"排行榜", pageCharts},
	}
	for _, st := range steps {
		s := newTestShell(ShellDeps{})
		s.page = pageHome
		tt := ui.NewTester(ShellView(s), 1100, 820)
		tt.Frame()
		if !tt.HasText(st.label) {
			t.Fatalf("侧栏缺少入口 %q：%v", st.label, tt.Texts())
		}
		if err := tt.Click(st.label); err != nil {
			t.Fatalf("点击侧栏入口 %q 失败: %v", st.label, err)
		}
		tt.Frame()
		if s.page != st.want {
			t.Fatalf("点击 %q 后 page=%v, want %v", st.label, s.page, st.want)
		}
	}
}

// TestSidebarSearchResultItemDynamic 覆盖搜索后动态出现「搜索结果」并回到上次结果。
func TestSidebarSearchResultItemDynamic(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	// 尚未搜索：侧栏没有「搜索结果」项。
	tt := ui.NewTester(ShellView(s), 1100, 820)
	tt.Frame()
	if tt.HasText("搜索结果") {
		t.Fatal("尚未搜索时不应出现「搜索结果」项")
	}
	// 模拟一次已完成的搜索。
	s.searchKeyword = "晴天"
	s.query = "晴天"
	s.results = mapRows([]domain.SearchSong{song("1", "晴天")})
	s.searchState = stateLoaded
	tt.Frame()
	if !tt.HasText("搜索结果") {
		t.Fatalf("搜索后应出现「搜索结果」项：%v", tt.Texts())
	}
	if err := tt.Click("搜索结果"); err != nil {
		t.Fatalf("点击「搜索结果」失败: %v", err)
	}
	tt.Frame()
	if s.page != pageSearch {
		t.Fatalf("点击「搜索结果」后 page=%v, want search", s.page)
	}
	if len(s.results) != 1 || s.results[0].Title != "晴天" {
		t.Fatalf("应回到上次搜索结果：results=%v", s.results)
	}
}

// TestSidebarPlaylistGroupsSplit 覆盖「我的歌单 / 收藏的歌单」两组拆分与折叠。
func TestSidebarPlaylistGroupsSplit(t *testing.T) {
	s := newTestShell(ShellDeps{MyPlaylists: func(ctx context.Context) ([]PlaylistRow, error) {
		return nil, nil
	}})
	s.loggedIn = true
	s.nickname = "测试用户"
	s.libraryState = stateLoaded
	s.playlists = []PlaylistRow{
		{CloudListID: 1, Title: "自建甲", Kind: "owned"},
		{CloudListID: 2, Title: "收藏乙", Kind: "collected"},
	}
	s.page = pageHome
	tt := ui.NewTester(ShellView(s), 1100, 900)
	tt.Frame()
	for _, want := range []string{"我的歌单", "收藏的歌单", "自建甲", "收藏乙"} {
		if !tt.HasText(want) {
			t.Fatalf("侧栏缺少 %q：%v", want, tt.Texts())
		}
	}
	// 折叠「我的歌单」：自建行隐藏，收藏组仍在。
	if err := tt.Click("我的歌单"); err != nil {
		t.Fatalf("折叠「我的歌单」失败: %v", err)
	}
	tt.Frame()
	if !s.mineCollapsed {
		t.Fatal("「我的歌单」应已折叠")
	}
	if tt.HasText("自建甲") {
		t.Fatal("折叠后自建歌单行应隐藏")
	}
	if !tt.HasText("收藏乙") {
		t.Fatal("收藏组不应受「我的歌单」折叠影响")
	}
}

// TestAccountMenuItems 覆盖底部账号菜单三项：我的主页 / 设置 / 退出登录。
func TestAccountMenuItems(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.nickname = "测试用户"
	s.libraryState = stateLoaded
	s.page = pageHome
	tt := ui.NewTester(ShellView(s), 1100, 900)
	tt.Frame()

	// 打开账户菜单。
	if err := tt.Click("账号菜单"); err != nil {
		t.Fatalf("点击账号菜单失败: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"我的主页", "设置", "退出登录"} {
		if !tt.HasText(want) {
			t.Fatalf("账户菜单缺少 %q：%v", want, tt.Texts())
		}
	}

	// 我的主页。
	if err := tt.Click("我的主页"); err != nil {
		t.Fatalf("点击我的主页失败: %v", err)
	}
	tt.Frame()
	if s.page != pageProfile {
		t.Fatalf("我的主页未打开：page=%v", s.page)
	}

	// 设置。
	s.page = pageHome
	tt.Frame()
	if err := tt.Click("账号菜单"); err != nil {
		t.Fatalf("再次打开账号菜单失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击设置失败: %v", err)
	}
	tt.Frame()
	if s.page != pageSettings {
		t.Fatalf("设置页未打开：page=%v", s.page)
	}
}

// TestHomePageStructure 覆盖新首页的结构：问候语+日期、每日推荐、今日为你推荐、
// 官方榜单、推荐歌单，以及本项目有端点的首页区块。
func TestHomePageStructure(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.discoveryStarted = true // 阻止 ensureDiscovery 用 nil 依赖改写各区块状态
	// 各区块状态置空，只为让标题骨架全部渲染（不依赖网络）。
	s.dailyState = stateEmpty
	s.rankState = stateEmpty
	s.topState = stateEmpty
	s.homeState = stateEmpty
	s.styleState = stateEmpty
	s.editorState = stateEmpty
	s.newSongState = stateEmpty
	s.newAlbumState = stateEmpty

	tt := ui.NewTester(ShellView(s), 1200, 1000)
	tt.Frame()
	for _, want := range []string{
		"星期", "每日推荐", "今日为你推荐", "官方榜单", "编辑精选", "新歌", "新碟",
	} {
		if !tt.HasText(want) {
			t.Fatalf("首页缺少区块 %q：%v", want, tt.Texts())
		}
	}
}

// TestDailyPageStates 覆盖独立「每日推荐」页的五态。
func TestDailyPageStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageDaily
	s.discoveryStarted = true
	s.loggedIn = true

	s.dailyState = stateLoading
	tt := ui.NewTester(ShellView(s), 1100, 820)
	tt.Frame()
	// 加载态头部用扫光骨架（Cloudy dailyPage 的 trackSkeleton 形态），
	// 标题与小标仍在，且不渲染任何歌曲文字。
	if !tt.HasText("每日歌曲推荐") || !tt.HasText("每日推荐") {
		t.Fatalf("加载态应显示头部标题：%v", tt.Texts())
	}
	if tt.HasText("晴天") {
		t.Fatalf("加载态不应有歌曲：%v", tt.Texts())
	}

	s.dailyState = stateError
	s.dailyErr = "boom"
	tt.Frame()
	if !tt.HasText("加载失败") {
		t.Fatalf("错误态应显示失败：%v", tt.Texts())
	}

	s.dailyState = stateEmpty
	tt.Frame()
	if !tt.HasText("今天没有每日推荐") {
		t.Fatalf("空态文案缺失：%v", tt.Texts())
	}

	s.dailyState = stateUnavailable
	tt.Frame()
	if !tt.HasText("接线后") {
		t.Fatalf("未接入态文案缺失：%v", tt.Texts())
	}

	s.dailyState = stateLoaded
	s.daily = mapRows([]domain.SearchSong{song("1", "晴天"), song("2", "夜曲")})
	tt.Frame()
	if !tt.HasText("每日推荐") || !tt.HasText("晴天") {
		t.Fatalf("已加载态应显示大卡与歌曲：%v", tt.Texts())
	}
}

// TestChartsPageStates 覆盖独立「排行榜」页的四态。
func TestChartsPageStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageCharts
	s.discoveryStarted = true

	s.rankState = stateLoading
	tt := ui.NewTester(ShellView(s), 1100, 820)
	tt.Frame()
	if !tt.HasText("加载中") {
		t.Fatalf("加载态应显示加载中：%v", tt.Texts())
	}

	s.rankState = stateError
	s.rankErr = "boom"
	tt.Frame()
	if !tt.HasText("加载失败") {
		t.Fatalf("错误态应显示失败：%v", tt.Texts())
	}

	s.rankState = stateEmpty
	tt.Frame()
	if !tt.HasText("榜单列表为空") {
		t.Fatalf("空态文案缺失：%v", tt.Texts())
	}

	s.rankState = stateLoaded
	id := uint64(9)
	s.ranks = []rankcatalog.Rank{
		{ID: &id, Title: "飙升榜", UpdateFrequency: "每日更新"},
	}
	tt.Frame()
	if !tt.HasText("飙升榜") {
		t.Fatalf("已加载态应显示榜单：%v", tt.Texts())
	}
}

// TestProfilePageStates 覆盖「我的主页」的登录/加载/错误/已加载。
func TestProfilePageStates(t *testing.T) {
	// 未登录：引导登录。
	s := newTestShell(ShellDeps{})
	s.page = pageProfile
	s.libraryState = stateUnavailable
	s.accountState = stateUnavailable
	tt := ui.NewTester(ShellView(s), 1100, 820)
	tt.Frame()
	if !tt.HasText("登录后查看我的主页") {
		t.Fatalf("未登录应引导登录：%v", tt.Texts())
	}

	// 已登录 + 加载中。
	s.loggedIn = true
	s.nickname = "测试用户"
	s.accountState = stateLoaded
	s.accountInfo = &AccountInfo{Nickname: "测试用户", Biography: "简介文本"}
	s.libraryState = stateLoading
	tt.Frame()
	if !tt.HasText("歌单加载中") {
		t.Fatalf("加载态缺少提示：%v", tt.Texts())
	}

	// 已登录 + 加载失败。
	s.libraryState = stateError
	s.libraryErr = "boom"
	tt.Frame()
	if !tt.HasText("歌单暂时不可用") {
		t.Fatalf("错误态缺少提示：%v", tt.Texts())
	}

	// 已登录 + 已加载：创建/收藏两组。
	s.libraryState = stateLoaded
	s.playlists = []PlaylistRow{
		{CloudListID: 1, Title: "自建甲", Kind: "owned", SongCount: 3},
		{CloudListID: 2, Title: "收藏乙", Kind: "collected", SongCount: 5},
	}
	tt.Frame()
	for _, want := range []string{"我的主页", "测试用户", "简介文本", "创建的歌单", "收藏的歌单", "自建甲", "收藏乙"} {
		if !tt.HasText(want) {
			t.Fatalf("已加载态缺少 %q：%v", want, tt.Texts())
		}
	}
}

// TestCommandPaletteHasMovedEntries 覆盖从侧栏移出的旧入口仍可从命令面板到达。
func TestCommandPaletteHasMovedEntries(t *testing.T) {
	s := newTestShell(ShellDeps{})
	labels := map[string]bool{}
	for _, it := range s.commands() {
		labels[it.label] = true
	}
	for _, want := range []string{
		"歌手分类", "歌单分类", "导入歌单", "最近播放", "云盘", "设置",
	} {
		if !labels[want] {
			t.Fatalf("命令面板缺少已移出侧栏的入口 %q", want)
		}
	}
}

// TestHomeLoadedRenders 覆盖首页各区块在「已加载」数据下的渲染路径
// （卡片墙 / 官方榜单网格 / 推荐歌单网格 / 新歌新碟等）。
func TestHomeLoadedRenders(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.discoveryStarted = true
	s.loggedIn = true
	s.daily = mapRows([]domain.SearchSong{song("1", "晴天"), song("2", "夜曲")})
	s.dailyState = stateLoaded
	s.homeRows = mapRows([]domain.SearchSong{song("3", "稻香"), song("4", "七里香")})
	s.homeState = stateLoaded
	id := uint64(9)
	s.ranks = []rankcatalog.Rank{
		{ID: &id, Title: "飙升榜", UpdateFrequency: "每日更新"},
		{ID: &id, Title: "新歌榜", UpdateFrequency: "每日更新"},
	}
	s.rankState = stateLoaded
	count := uint64(23456)
	s.topCards = []playlistcard.PlaylistCard{{
		ID: "home-1", Title: "推荐歌单X", Creator: "小编",
		Metadata: playlistcard.PlaylistMetadata{PlayCount: &count},
	}}
	s.topState = stateLoaded
	s.rankPreviewFor = s.rankGen
	s.rankPreview = map[uint64][]SearchRow{9: mapRows([]domain.SearchSong{song("r1", "试听曲")})}
	s.rankPreviewState = map[uint64]searchState{9: stateLoaded}
	s.rankPreviewErr = make(map[uint64]string)
	s.newSongState = stateEmpty
	s.newAlbumState = stateEmpty
	s.styleState = stateEmpty
	s.editorState = stateEmpty

	tt := ui.NewTester(ShellView(s), 1400, 1400)
	tt.Frame()
	for _, want := range []string{"每日推荐", "今日为你推荐", "推荐歌单X", "2万", "官方榜单", "稻香", "七里香", "飙升榜", "试听曲"} {
		if !tt.HasText(want) {
			t.Fatalf("首页已加载渲染缺少 %q：%v", want, tt.Texts())
		}
	}
}

// TestChartsPageLoadedAll 覆盖排行榜页「官方榜单 + 全部榜单」的渲染。
func TestChartsPageLoadedAll(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageCharts
	s.discoveryStarted = true
	for i := 0; i < 7; i++ {
		id := uint64(100 + i)
		s.ranks = append(s.ranks, rankcatalog.Rank{ID: &id, Title: "榜单" + string(rune('A'+i)), UpdateFrequency: "每日更新"})
	}
	s.rankState = stateLoaded
	tt := ui.NewTester(ShellView(s), 1200, 900)
	tt.Frame()
	if !tt.HasText("全部榜单") {
		t.Fatalf("超过 4 个榜单应显示「全部榜单」：%v", tt.Texts())
	}
	// 官方榜单沿用首页 chartCard：带前三首试听区。
	if !tt.HasText("暂无试听") {
		t.Fatalf("官方榜单卡应渲染试听区：%v", tt.Texts())
	}
	if !tt.HasText("榜单G") {
		t.Fatalf("全部榜单应渲染剩余榜单：%v", tt.Texts())
	}
	// 网格宽度按内容宽（去掉侧栏与页边距）算，最后一列不能越到窗口右缘外。
	if last, ok := tt.Find("榜单G"); ok {
		if right := last.X + last.W; right > 1200-PageInset+0.5 {
			t.Fatalf("全部榜单越出内容区：最后一列右缘 %v > %v", right, 1200-PageInset)
		}
	}
}

// TestDailyWideRender 在宽窗下渲染日推大卡，覆盖内嵌歌曲表与日期水印分支。
func TestDailyWideRender(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageDaily
	s.discoveryStarted = true
	s.loggedIn = true
	s.daily = mapRows([]domain.SearchSong{song("1", "晴天"), song("2", "夜曲"), song("3", "稻香")})
	s.dailyState = stateLoaded
	tt := ui.NewTester(ShellView(s), 1600, 900)
	tt.Frame()
	if !tt.HasText("晴天") || !tt.HasText("每日推荐") {
		t.Fatalf("宽窗日推应展示内嵌歌曲：%v", tt.Texts())
	}
}

// TestHomeNoteAndLastSearchFallback 覆盖首页 homeNote 提示分支，以及
// 「搜索结果」在结果已失效时同关键词重搜的回退路径。
func TestHomeNoteAndLastSearchFallback(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.discoveryStarted = true
	s.homeState = stateLoaded
	s.homeRows = mapRows([]domain.SearchSong{song("1", "晴天")})
	s.homeNote = "暂时没有新的推荐：稍后再换一批"
	tt := ui.NewTester(ShellView(s), 1200, 900)
	tt.Frame()
	if !tt.HasText("暂时没有新的推荐") {
		t.Fatalf("首页 homeNote 未渲染：%v", tt.Texts())
	}

	// 结果已失效：openLastSearch 会用同一关键词重搜（不引入新排序）。
	s2 := newTestShell(ShellDeps{})
	s2.searchKeyword = "晴天"
	s2.searchState = stateIdle
	s2.results = nil
	s2.openLastSearch()
	if s2.page != pageSearch {
		t.Fatalf("openLastSearch 应切到搜索页：page=%v", s2.page)
	}
}

// TestCollapsedSidebarIconsOnly 覆盖折叠态：导航只留图标，但歌单不藏起来——
// 直接铺出全部歌单封面，点一下直达详情页，侧栏保持折叠不展开。
func TestCollapsedSidebarIconsOnly(t *testing.T) {
	rows := []PlaylistRow{
		{CloudListID: 1, Title: "自建甲", Kind: "owned", SongCount: 3},
		{CloudListID: 2, Title: "收藏乙", Kind: "collected", SongCount: 5},
	}
	s := newTestShell(ShellDeps{
		MyPlaylists: func(context.Context) ([]PlaylistRow, error) { return rows, nil },
		PlaylistTracks: func(context.Context, uint64) ([]domain.SearchSong, error) {
			return nil, nil
		},
	})
	s.loggedIn = true
	s.libraryState = stateLoaded
	s.playlists = rows
	s.sidebarCollapsed = true
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	texts := tt.Texts()
	for _, hidden := range []string{"全局搜索", "我的歌单", "收藏的歌单"} {
		for _, text := range texts {
			if text == hidden {
				t.Fatalf("折叠侧栏不应再绘制 %q：%v", hidden, texts)
			}
		}
	}
	for _, entry := range []string{"搜索", "展开侧栏", "自建甲", "收藏乙"} {
		if !tt.HasText(entry) {
			t.Fatalf("折叠侧栏应保留 %q：%v", entry, texts)
		}
	}
	// 折叠态歌单入口与导航行同一条竖轴（中心都在 32）。
	nav, okNav := tt.Find("为你推荐")
	mine, okMine := tt.Find("自建甲")
	if !okNav || !okMine {
		t.Fatalf("折叠态缺少导航行或歌单行：nav=%v mine=%v", okNav, okMine)
	}
	if nav.X+nav.W/2 != mine.X+mine.W/2 {
		t.Fatalf("折叠态歌单行与导航行未对齐：nav cx=%v mine cx=%v",
			nav.X+nav.W/2, mine.X+mine.W/2)
	}
	// 点一下直达歌单详情，侧栏保持折叠。
	if err := tt.Click("自建甲"); err != nil {
		t.Fatalf("折叠态应可点歌单封面: %v", err)
	}
	tt.Frame()
	if !s.sidebarCollapsed {
		t.Fatal("点歌单不应展开侧栏")
	}
	if s.page != pagePlaylist || s.detailRow.CloudListID != 1 {
		t.Fatalf("点歌单应直接进详情页：page=%v id=%d", s.page, s.detailRow.CloudListID)
	}
}
