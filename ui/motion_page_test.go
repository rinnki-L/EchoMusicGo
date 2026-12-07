package ui

// 批次 3：切页方向推入的帧级断言。
//
// 同层切页从下 +10 浮入，340ms 后回到原位；前进/后退的位移方向单独钉住。

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func TestPageSlideOffsetDirections(t *testing.T) {
	cases := []struct {
		next, prev page
		x, y       float32
	}{
		{pageAlbum, pageSearch, 34, 0},  // 进入详情：从右
		{pageSearch, pageAlbum, -24, 0}, // 返回列表：从左
		{pageCharts, pageHome, 0, 10},   // 同层：从下
		{pageTracks, pagePlaylist, 0, 10},
	}
	for _, tc := range cases {
		x, y := pageSlideOffset(tc.next, tc.prev)
		if x != tc.x || y != tc.y {
			t.Fatalf("%v→%v 位移 = (%.0f,%.0f)，want (%.0f,%.0f)",
				tc.prev, tc.next, x, y, tc.x, tc.y)
		}
	}
}

func TestPageSlideSameLayerRisesThenSettles(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.discoveryStarted = true
	tt := ui.NewTester(ShellView(s), 1200, 800)
	tt.Frame() // 首帧只记下当前页，不播放入场

	s.navigate(pageSearch)
	tt.Frame()
	start, ok := tt.Find("搜索歌曲、歌手与专辑")
	if !ok {
		t.Fatalf("搜索页标题缺失：%q", tt.Texts())
	}
	// 同层从下 +10 开始：首帧应该比落定位置低。
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	end, ok := tt.Find("搜索歌曲、歌手与专辑")
	if !ok {
		t.Fatal("落定后搜索页标题缺失")
	}
	if start.Y <= end.Y {
		t.Fatalf("同层切页没有从下浮入：start.Y=%.1f end.Y=%.1f", start.Y, end.Y)
	}
	if d := start.Y - end.Y; d < 6 || d > 14 {
		t.Fatalf("同层切页位移不符：%.1f", d)
	}
}

func TestPageSlidePushFromRight(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	tt := ui.NewTester(ShellView(s), 1200, 800)
	tt.Frame()

	// 直接切到专辑详情（详情页高一层的规则由 pageSlideOffset 钉住；
	// 这里验证真实页面确实向右偏）。
	s.page = pageAlbum
	tt.Frame()
	start, ok := tt.Find("专辑")
	if !ok {
		t.Fatalf("专辑页标题缺失：%q", tt.Texts())
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	end, ok := tt.Find("专辑")
	if !ok {
		t.Fatal("落定后专辑页标题缺失")
	}
	if start.X <= end.X {
		t.Fatalf("进入详情页没有从右推入：start.X=%.1f end.X=%.1f", start.X, end.X)
	}
}

func TestPageEntriesStaggerOnEnter(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	tt := ui.NewTester(ShellView(s), 1200, 800)
	tt.Frame()

	s.navigate(pageHome)
	tt.Frame()
	start, ok := tt.Find("今日为你推荐")
	if !ok {
		t.Fatalf("首页区块标题缺失：%q", tt.Texts())
	}
	// 页面自身 +10、条目 +4，首帧应明显低于落定位置。
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	end, ok := tt.Find("今日为你推荐")
	if !ok {
		t.Fatal("落定后首页区块标题缺失")
	}
	if start.Y <= end.Y {
		t.Fatalf("首页条目没有上浮：start.Y=%.1f end.Y=%.1f", start.Y, end.Y)
	}
	if d := start.Y - end.Y; d < 8 {
		t.Fatalf("首页条目位移太小：%.1f", d)
	}
}

func TestAlbumEntriesRise(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	tt := ui.NewTester(ShellView(s), 1200, 800)
	tt.Frame() // 首帧记下 pageSearch
	s.albumID = 7
	s.albumTitle = "叶惠美"
	s.albumInfo = albumInfoOf(7, "叶惠美")
	s.albumInfoState = stateLoaded
	s.albumSongs.rows = mapRows([]domain.SearchSong{song("1", "以父之名"), song("2", "晴天")})
	s.albumSongs.state = stateLoaded
	s.page = pageAlbum
	tt.Frame()
	start, ok := tt.Find("1. 以父之名  ·  歌手")
	if !ok {
		t.Fatalf("专辑页首帧缺少曲目：%q", tt.Texts())
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	end, ok := tt.Find("1. 以父之名  ·  歌手")
	if !ok {
		t.Fatal("专辑页落定后缺少曲目")
	}
	if start.Y <= end.Y {
		t.Fatalf("专辑条目没有上浮：start.Y=%.1f end.Y=%.1f", start.Y, end.Y)
	}
}

func TestSearchEntriesRise(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	tt := ui.NewTester(ShellView(s), 1200, 800)
	tt.Frame()
	s.results = []SearchRow{{Title: "晴天", Artists: "周杰伦", Song: song("1", "晴天")}}
	s.searchState = stateLoaded
	s.searchKeyword = "晴天"
	s.searchCommitted = true
	s.navigate(pageSearch)
	tt.Frame()
	start, ok := tt.Find("晴天")
	if !ok {
		t.Fatalf("搜索首帧缺少结果：%q", tt.Texts())
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	end, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("搜索落定后缺少结果")
	}
	if start.Y <= end.Y {
		t.Fatalf("搜索结果没有上浮：start.Y=%.1f end.Y=%.1f", start.Y, end.Y)
	}
}

func TestPlaylistEntriesRise(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	tt := ui.NewTester(ShellView(s), 1200, 800)
	tt.Frame()
	s.detailRow = PlaylistRow{Title: "通勤路上", SongCount: 2}
	s.detailTracks = mapRows([]domain.SearchSong{song("1", "第一首"), song("2", "第二首")})
	s.detailState = stateLoaded
	s.page = pagePlaylist
	tt.Frame()
	start, ok := tt.Find("1. 第一首  ·  歌手")
	if !ok {
		t.Fatalf("歌单首帧缺少曲目：%q", tt.Texts())
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	end, ok := tt.Find("1. 第一首  ·  歌手")
	if !ok {
		t.Fatal("歌单落定后缺少曲目")
	}
	if start.Y <= end.Y {
		t.Fatalf("歌单条目没有上浮：start.Y=%.1f end.Y=%.1f", start.Y, end.Y)
	}
}

func TestPageExitOffsetDirections(t *testing.T) {
	cases := []struct {
		next, prev page
		x, y       float32
	}{
		{pageAlbum, pageSearch, -24, 0}, // 前进：旧页向左
		{pageSearch, pageAlbum, 34, 0},  // 后退：旧页向右
		{pageCharts, pageHome, 0, 10},   // 同层：旧页向下
	}
	for _, tc := range cases {
		x, y := pageExitOffset(tc.next, tc.prev)
		if x != tc.x || y != tc.y {
			t.Fatalf("%v→%v 旧页位移 = (%.0f,%.0f)，want (%.0f,%.0f)",
				tc.prev, tc.next, x, y, tc.x, tc.y)
		}
	}
}

func TestPageExitMovesWhileNewPageEnters(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	tt := ui.NewTester(ShellView(s), 1200, 800)
	tt.Frame()
	base, ok := tt.Find("搜索歌曲、歌手与专辑")
	if !ok {
		t.Fatalf("搜索页标题缺失：%q", tt.Texts())
	}

	s.navigate(pageHome)
	tt.Frame()
	// 同层切页：旧页从 0 向 +10 退场、新页从 +10 进来。
	tt.Advance(170 * time.Millisecond)
	tt.Frame()
	mid, ok := tt.Find("搜索歌曲、歌手与专辑")
	if !ok {
		t.Fatalf("退场中的旧页标题缺失：%q", tt.Texts())
	}
	dy := mid.Y - base.Y
	if dy <= 0 || dy >= 10 {
		t.Fatalf("旧页 170ms 位移不在 0 与目标 10 之间：dy=%.2f", dy)
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("搜索歌曲、歌手与专辑"); ok {
		t.Fatal("340ms 后旧页仍被构建")
	}
}

func TestPageCrossfadeMidpoint(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	tt := ui.NewTester(ShellView(s), 1200, 800)
	tt.Frame()
	s.navigate(pageHome)
	tt.Frame()
	st := s.pageSlide()
	if st.newOp != 0 || st.oldOp != 1 {
		t.Fatalf("切页首帧透明度应 0/1，得到 new=%.2f old=%.2f", st.newOp, st.oldOp)
	}
	tt.Advance(170 * time.Millisecond)
	tt.Frame()
	st = s.pageSlide()
	if st.newOp <= 0 || st.newOp >= 1 || st.oldOp <= 0 || st.oldOp >= 1 {
		t.Fatalf("170ms 交叉淡化没有中间值：new=%.2f old=%.2f", st.newOp, st.oldOp)
	}
	// 新页透明度到 1（约 220ms）后旧页就必须停止构建，不必等到 340ms 位移结束。
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("搜索歌曲、歌手与专辑"); ok {
		t.Fatal("新页已不透明，旧页仍在构建")
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	st = s.pageSlide()
	if st.newOp != 1 {
		t.Fatalf("落定后新页透明度应为 1，得到 %.2f", st.newOp)
	}
	if _, ok := tt.Find("搜索歌曲、歌手与专辑"); ok {
		t.Fatal("落定后旧页仍在构建")
	}
}

func TestPageCrossfadeFollowsMotionMode(t *testing.T) {
	// 关闭档：位移和淡入淡出都不播，旧页不构建。
	off := newTestShell(ShellDeps{})
	off.motionLevel = motionOff
	off.page = pageSearch
	tt := ui.NewTester(ShellView(off), 1200, 800)
	tt.Frame()
	off.navigate(pageHome)
	tt.Frame()
	if st := off.pageSlide(); st.fade || st.newOp != 1 || st.oldOp != 0 {
		t.Fatalf("关闭档仍在过渡：fade=%v new=%.2f old=%.2f", st.fade, st.newOp, st.oldOp)
	}
	if _, ok := tt.Find("搜索歌曲、歌手与专辑"); ok {
		t.Fatal("关闭档不应构建离场旧页")
	}

	// 简洁档：只做交叉淡化，不做位移。
	lite := newTestShell(ShellDeps{})
	lite.motionLevel = motionLite
	lite.page = pageSearch
	tt2 := ui.NewTester(ShellView(lite), 1200, 800)
	tt2.Frame()
	base, ok := tt2.Find("搜索歌曲、歌手与专辑")
	if !ok {
		t.Fatalf("搜索页标题缺失：%q", tt2.Texts())
	}
	lite.navigate(pageHome)
	tt2.Frame()
	tt2.Advance(170 * time.Millisecond)
	tt2.Frame()
	st := lite.pageSlide()
	if !st.fade || st.move {
		t.Fatalf("简洁档应为只淡入淡出：fade=%v move=%v", st.fade, st.move)
	}
	if st.newOp <= 0 || st.newOp >= 1 || st.oldOp <= 0 || st.oldOp >= 1 {
		t.Fatalf("简洁档 170ms 透明度没有中间值：new=%.2f old=%.2f", st.newOp, st.oldOp)
	}
	mid, ok := tt2.Find("搜索歌曲、歌手与专辑")
	if !ok {
		t.Fatalf("简洁档离场旧页缺失：%q", tt2.Texts())
	}
	if mid.X != base.X || mid.Y != base.Y {
		t.Fatalf("简洁档旧页不应位移：base=%+v mid=%+v", base, mid)
	}
}
