package ui

// 「为你推荐」首页台历 deck / 推荐歌单网格 / 官方榜单试听的测试。
//
// 覆盖：
//   - deck 四页（每日推荐 / 为你推荐 / 官方榜单 / 私人 FM）各自的真实内容；
//   - 右侧书签切换、底部翻页条、页面计数；
//   - 上拉手势翻页（指针拖拽）；
//   - 今日为你推荐：推荐歌单网格（复用 top_playlists）、播放数、最多两排；
//   - 官方榜单：84×84 卡 + 前 3 首试听，以及 loading / empty / error /
//     unavailable 四态；点试听行从该首开始播。

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
)

// deckTestShell 构造一个四个 deck 页都有真实数据的 Shell。
func deckTestShell() *Shell {
	s := newTestShell(ShellDeps{
		PersonalFMNext: func(ctx context.Context) ([]FMTrack, error) { return nil, nil },
	})
	s.page = pageHome
	s.discoveryStarted = true
	s.loggedIn = true
	s.nickname = "测试用户"
	s.daily = mapRows([]domain.SearchSong{song("d1", "晴天"), song("d2", "夜曲"), song("d3", "稻香")})
	s.dailyState = stateLoaded
	s.homeRows = mapRows([]domain.SearchSong{song("h1", "七里香"), song("h2", "告白气球")})
	s.homeState = stateLoaded
	s.ranks = []rankcatalog.Rank{
		{ID: u64Ptr(101), Title: "飙升榜", UpdateFrequency: "每日更新"},
		{ID: u64Ptr(102), Title: "新歌榜", UpdateFrequency: "每日更新"},
	}
	s.rankState = stateLoaded
	s.rankPreviewFor = s.rankGen // 阻止 ensureRankPreviews 覆盖测试数据
	s.rankPreview = map[uint64][]SearchRow{
		101: mapRows([]domain.SearchSong{song("p1", "试听一"), song("p2", "试听二"), song("p3", "试听三")}),
	}
	s.rankPreviewState = map[uint64]searchState{101: stateLoaded, 102: stateEmpty}
	s.rankPreviewErr = make(map[uint64]string)
	s.topCards = nil
	for i := 0; i < 20; i++ {
		count := uint64(123456)
		s.topCards = append(s.topCards, playlistcard.PlaylistCard{
			ID: "top-" + string(rune('a'+i)), Title: "推荐歌单" + string(rune('A'+i)),
			Creator: "小编", Metadata: playlistcard.PlaylistMetadata{PlayCount: &count},
		})
	}
	s.topState = stateLoaded
	s.newSongState = stateEmpty
	s.newAlbumState = stateEmpty
	s.styleState = stateEmpty
	s.editorState = stateEmpty
	return s
}

func u64Ptr(v uint64) *uint64 { return &v }

// driveDeck 反复推进时钟，直到台历停在一页上（每步 250ms，够弹簧收敛）。
func driveDeck(tt *ui.Tester, s *Shell, want deckPage) bool {
	for i := 0; i < 30; i++ {
		if s.deck.front == want && !s.deck.flipping {
			return true
		}
		tt.Advance(250 * time.Millisecond)
	}
	return s.deck.front == want && !s.deck.flipping
}

// TestHomeDeckTabsSwitchPages 覆盖四页书签切换、底部翻页条与页码。
func TestHomeDeckTabsSwitchPages(t *testing.T) {
	s := deckTestShell()
	tt := ui.NewTester(ShellView(s), 1500, 1000)
	tt.Frame()
	if s.deck.front != deckDaily {
		t.Fatalf("初始前页 = %v, want 每日推荐", s.deck.front)
	}
	if !tt.HasText("每日推荐") || !tt.HasText("晴天") {
		t.Fatalf("每日推荐页未渲染：%v", tt.Texts())
	}
	if !tt.HasText("1 / 4") {
		t.Fatalf("底部条应显示 1 / 4：%v", tt.Texts())
	}

	// 书签逐页翻到「为你推荐」。
	if err := tt.Click("翻到为你推荐"); err != nil {
		t.Fatalf("点书签「为你推荐」失败: %v", err)
	}
	if !driveDeck(tt, s, deckPick) {
		t.Fatalf("未翻到为你推荐：front=%v flipping=%v", s.deck.front, s.deck.flipping)
	}
	if !tt.HasText("根据你的口味推荐") || !tt.HasText("七里香") {
		t.Fatalf("为你推荐页未渲染：%v", tt.Texts())
	}
	if !tt.HasText("2 / 4") {
		t.Fatalf("翻页后页码应为 2 / 4：%v", tt.Texts())
	}

	// 官方榜单页：直接置为前页（书签逐页翻到同一目标已由上一段覆盖）。
	s.deck.front = deckCharts
	tt.Frame()
	if !tt.HasText("官方榜单 · 每日更新") || !tt.HasText("飙升榜") {
		t.Fatalf("官方榜单页未渲染：%v", tt.Texts())
	}

	// 私人 FM 页。
	s.deck.front = deckFM
	tt.Frame()
	if !tt.HasText("听见更多好音乐") {
		t.Fatalf("私人 FM 页未渲染：%v", tt.Texts())
	}

	// 底部翻页条：点一下就翻到下一页（立即改 front，动画随后完成）。
	if err := tt.Click("翻到下一页 每日推荐"); err != nil {
		t.Fatalf("点底部翻页条失败: %v", err)
	}
	if s.deck.front != deckDaily {
		t.Fatalf("底部条翻页后 front=%v, want 每日推荐", s.deck.front)
	}
}

// TestHomeDeckPullGesture 覆盖在卡片脚下往上拉过 2/5 后翻页。
func TestHomeDeckPullGesture(t *testing.T) {
	s := deckTestShell()
	tt := ui.NewTester(ShellView(s), 1500, 1000)
	tt.Frame()
	r := s.deck.bounds
	if r.W <= 0 {
		t.Fatal("台历没有布局矩形")
	}
	x, y := r.X+r.W/2, r.Y+deckDailyHeight-20
	tt.Move(x, y)
	tt.Frame()
	tt.Press(x, y)
	tt.Move(x, y-180)
	tt.Release(x, y-180)
	tt.Frame()
	if !driveDeck(tt, s, deckPick) {
		t.Fatalf("上拉手势未翻页：front=%v pullMax=%.2f", s.deck.front, s.deck.pullMax)
	}
}

// TestHomePlaylistGrid 覆盖今日为你推荐的歌单网格、播放数与两排上限。
func TestHomePlaylistGrid(t *testing.T) {
	s := deckTestShell()
	tt := ui.NewTester(ShellView(s), 1200, 1000)
	tt.Frame()
	for _, want := range []string{"今日为你推荐", "推荐歌单A", "推荐歌单H", "12万"} {
		if !tt.HasText(want) {
			t.Fatalf("推荐歌单网格缺少 %q：%v", want, tt.Texts())
		}
	}
	// 1200 宽下 4 列 × 2 排 = 8 张，第 9 张（I）起不渲染。
	if tt.HasText("推荐歌单I") {
		t.Fatalf("超过两排的歌单不应渲染：%v", tt.Texts())
	}
	// 点歌单卡进入曲目页（公开歌单两跳链由 deps 提供，这里只看导航）。
	if err := tt.Click("推荐歌单A"); err != nil {
		t.Fatalf("点歌单卡失败: %v", err)
	}
	tt.Frame()
	if s.page != pageTracks {
		t.Fatalf("点歌单卡后 page=%v, want tracks", s.page)
	}
	if s.tracksTitle != "推荐歌单A" {
		t.Fatalf("曲目页标题=%q", s.tracksTitle)
	}
}

// TestHomeChartPreviewStates 覆盖榜单试听四态、点行播放与卡面导航。
func TestHomeChartPreviewStates(t *testing.T) {
	s := deckTestShell()
	s.ranks = append(s.ranks, rankcatalog.Rank{ID: u64Ptr(103), Title: "热歌榜"})
	s.ranks = append(s.ranks, rankcatalog.Rank{ID: u64Ptr(104), Title: "国风榜"})
	s.rankPreview[101] = mapRows([]domain.SearchSong{song("p1", "试听一"), song("p2", "试听二")})
	s.rankPreviewState[101] = stateLoaded
	s.rankPreviewState[102] = stateEmpty
	s.rankPreviewState[103] = stateError
	s.rankPreviewErr[103] = "boom"
	s.rankPreviewState[104] = stateLoading

	tt := ui.NewTester(ShellView(s), 1400, 1600)
	tt.Frame()
	for _, want := range []string{"试听一", "暂无试听", "试听加载失败：boom"} {
		if !tt.HasText(want) {
			t.Fatalf("榜单试听缺少 %q：%v", want, tt.Texts())
		}
	}
	if tt.HasText("试听二") && !tt.HasText("试听一") {
		t.Fatal("已加载榜单应同时显示前两首")
	}

	// 点第二首试听：队列换成该榜单前三首，并播这一首。
	if err := tt.Click("试听二"); err != nil {
		t.Fatalf("点试听行失败: %v", err)
	}
	tt.Frame()
	if s.nowPlaying.ID != "p2" {
		t.Fatalf("点试听后 nowPlaying=%q, want p2", s.nowPlaying.ID)
	}
	if got := s.queue.Items(); len(got) != 2 || got[0].ID != "p1" {
		t.Fatalf("试听队列=%v", got)
	}
}

// TestHomeChartPreviewUnavailable 覆盖未接入 RankSongs 时的诚实提示。
func TestHomeChartPreviewUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.discoveryStarted = true
	id := uint64(7)
	s.ranks = []rankcatalog.Rank{{ID: &id, Title: "飙升榜"}}
	s.rankState = stateLoaded
	s.rankGen = 3
	s.rankPreviewFor = 0
	tt := ui.NewTester(ShellView(s), 1200, 900)
	tt.Frame()
	if !tt.HasText("未接入榜单曲目服务") {
		t.Fatalf("未接入时应诚实提示：%v", tt.Texts())
	}
}

// TestHomeDeckSinglePage 覆盖只有一页时的台历：没有翻页条、书签仍只有一个。
func TestHomeDeckSinglePage(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.discoveryStarted = true
	s.daily = mapRows([]domain.SearchSong{song("d1", "晴天")})
	s.dailyState = stateLoaded
	s.rankState = stateEmpty
	s.topState = stateEmpty
	s.homeState = stateEmpty
	s.newSongState = stateEmpty
	s.newAlbumState = stateEmpty
	s.styleState = stateEmpty
	s.editorState = stateEmpty
	tt := ui.NewTester(ShellView(s), 1200, 900)
	tt.Frame()
	if s.deck.front != deckDaily {
		t.Fatalf("单页台历 front=%v, want 每日推荐", s.deck.front)
	}
	if tt.HasText("翻到下一页") {
		t.Fatalf("单页台历不应有翻页条：%v", tt.Texts())
	}
}

// TestHomeDeckEmpty 覆盖没有任何页时台历不渲染、也不 panic。
func TestHomeDeckEmpty(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.discoveryStarted = true
	for _, st := range []*searchState{&s.dailyState, &s.rankState, &s.topState,
		&s.homeState, &s.newSongState, &s.newAlbumState, &s.styleState, &s.editorState} {
		*st = stateEmpty
	}
	tt := ui.NewTester(ShellView(s), 1200, 900)
	tt.Frame()
	if s.deck.bounds.W != 0 {
		t.Fatalf("空台历不应占布局：%+v", s.deck.bounds)
	}
}

// TestHomeRecommendedPlaylistStates 覆盖今日为你推荐的三态。
func TestHomeRecommendedPlaylistStates(t *testing.T) {
	steps := []struct {
		state searchState
		want  string
	}{
		{stateLoading, "加载中"},
		{stateError, "加载失败"},
		{stateEmpty, "推荐歌单为空"},
		{stateUnavailable, "接线后"},
	}
	for _, st := range steps {
		s := newTestShell(ShellDeps{})
		s.page = pageHome
		s.discoveryStarted = true
		s.topState = st.state
		s.topErr = "boom"
		s.dailyState = stateEmpty
		s.rankState = stateEmpty
		s.newSongState = stateEmpty
		s.newAlbumState = stateEmpty
		s.styleState = stateEmpty
		s.editorState = stateEmpty
		tt := ui.NewTester(ShellView(s), 1200, 900)
		tt.Frame()
		if !tt.HasText(st.want) {
			t.Fatalf("state=%v 缺少 %q：%v", st.state, st.want, tt.Texts())
		}
	}
}

// TestHomeOfficialChartStates 覆盖官方榜单区块的三态（与独立页共用一个状态）。
func TestHomeOfficialChartStates(t *testing.T) {
	steps := []struct {
		state searchState
		want  string
	}{
		{stateLoading, "加载中"},
		{stateError, "加载失败"},
		{stateEmpty, "榜单列表为空"},
	}
	for _, st := range steps {
		s := newTestShell(ShellDeps{})
		s.page = pageHome
		s.discoveryStarted = true
		s.rankState = st.state
		s.rankErr = "boom"
		s.dailyState = stateEmpty
		s.topState = stateEmpty
		s.homeState = stateEmpty
		s.newSongState = stateEmpty
		s.newAlbumState = stateEmpty
		s.styleState = stateEmpty
		s.editorState = stateEmpty
		tt := ui.NewTester(ShellView(s), 1200, 900)
		tt.Frame()
		if !tt.HasText(st.want) {
			t.Fatalf("state=%v 缺少 %q：%v", st.state, st.want, tt.Texts())
		}
	}
}

// TestRankPreviewsLoad 覆盖 rank_audio 试听的真实拉取路径：并发、截前 3 首、
// 空结果与错误各归各态。
func TestRankPreviewsLoad(t *testing.T) {
	calls := make(chan func(), 4)
	s := newTestShell(ShellDeps{})
	s.ranks = []rankcatalog.Rank{
		{ID: u64Ptr(1), Title: "甲"},
		{ID: u64Ptr(2), Title: "乙"},
		{ID: u64Ptr(3), Title: "丙"},
	}
	s.rankGen = 5
	s.rankState = stateLoaded
	s.update = func(fn func()) { calls <- fn }
	s.deps.RankSongs = func(ctx context.Context, id uint64) ([]domain.SearchSong, error) {
		switch id {
		case 1:
			return []domain.SearchSong{song("a", "一"), song("b", "二"), song("c", "三"), song("d", "四")}, nil
		case 2:
			return nil, nil
		default:
			return nil, context.DeadlineExceeded
		}
	}
	s.loadRankPreviews()
	for i := 0; i < 3; i++ {
		(<-calls)()
	}
	if got := s.rankPreviewState[1]; got != stateLoaded {
		t.Fatalf("榜单 1 状态=%v", got)
	}
	if len(s.rankPreview[1]) != 3 {
		t.Fatalf("试听应截前 3 首：%d", len(s.rankPreview[1]))
	}
	if got := s.rankPreviewState[2]; got != stateEmpty {
		t.Fatalf("榜单 2 状态=%v", got)
	}
	if got := s.rankPreviewState[3]; got != stateError {
		t.Fatalf("榜单 3 状态=%v", got)
	}
	if s.rankPreviewErr[3] == "" {
		t.Fatal("错误态应保留原因")
	}
}

// TestPlayRankPreviewLoadedPlays 覆盖「播放榜首」已有试听时直接播放。
func TestPlayRankPreviewLoadedPlays(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.rankPreview = map[uint64][]SearchRow{
		9: mapRows([]domain.SearchSong{song("p1", "试听一"), song("p2", "试听二")}),
	}
	s.rankPreviewState = map[uint64]searchState{9: stateLoaded}
	s.rankPreviewErr = make(map[uint64]string)
	s.playRankPreview(rankcatalog.Rank{ID: u64Ptr(9), Title: "飙升榜"}, 1)
	if s.nowPlaying.ID != "p2" {
		t.Fatalf("nowPlaying=%q, want p2", s.nowPlaying.ID)
	}
	if got := s.queue.Items(); len(got) != 2 || got[1].ID != "p2" {
		t.Fatalf("队列=%v", got)
	}
}
