package ui

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/player"
	"probe/services"
)

// 接线契约：main.go 直接传 *services.Queue / *player.Player 即可。
var (
	_ Queue         = (*services.Queue)(nil)
	_ PlayerControl = (*player.Player)(nil)
)

// fakePlayer 记录播放栏调用，不碰声卡。
type fakePlayer struct {
	playing bool
	volume  float64
	pos     time.Duration
	dur     time.Duration
	seeks   int
}

func (p *fakePlayer) Play()                   { p.playing = true }
func (p *fakePlayer) Pause()                  { p.playing = false }
func (p *fakePlayer) Stop()                   { p.playing = false }
func (p *fakePlayer) Playing() bool           { return p.playing }
func (p *fakePlayer) SetVolume(v float64)     { p.volume = v }
func (p *fakePlayer) Position() time.Duration { return p.pos }
func (p *fakePlayer) Duration() time.Duration { return p.dur }
func (p *fakePlayer) Seek(t time.Duration)    { p.seeks++; p.pos = t }

func newTestShell(deps ShellDeps) *Shell {
	if deps.Login.CurrentUser == nil {
		deps.Login.CurrentUser = func() (string, bool) { return "", false }
	}
	s := NewShell(deps)
	// 既有测试默认断言的是旧的「发现」页；生产默认页改为 pageHome 后，
	// 测试助手固定到 pageDiscover，保持原有行为（新首页用例显式设置 pageHome）。
	s.page = pageDiscover
	return s
}

func song(id, title string) domain.SearchSong {
	return domain.SearchSong{SongSummary: domain.SongSummary{
		ID:      id,
		Title:   title,
		Artists: []domain.ArtistRef{{Name: "歌手"}},
	}}
}

func TestNavigationKeepsPageState(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.navigate(pageSearch)
	s.query = "晴天"
	gen := s.beginSearch("晴天")
	s.applySearch(gen, []domain.SearchSong{song("1", "晴天")}, nil)
	if s.searchState != stateLoaded || len(s.results) != 1 {
		t.Fatalf("搜索未进入 loaded：state=%v len=%d", s.searchState, len(s.results))
	}

	s.navigate(pageDiscover)
	s.navigate(pageLibrary)
	s.navigate(pageSearch)
	if s.page != pageSearch {
		t.Fatalf("page = %v, want search", s.page)
	}
	if s.searchState != stateLoaded || len(s.results) != 1 || s.query != "晴天" {
		t.Fatalf("切页后搜索状态丢失：state=%v len=%d query=%q",
			s.searchState, len(s.results), s.query)
	}
}

func TestSearchStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.navigate(pageSearch)

	// idle + 空关键词
	s.query = "   "
	s.doSearch()
	if s.searchState != stateIdle || !strings.Contains(s.searchStatus, "请输入") {
		t.Fatalf("空关键词应保持 idle：state=%v status=%q", s.searchState, s.searchStatus)
	}

	// loading
	s.query = "晴天"
	gen := s.beginSearch("晴天")
	if s.searchState != stateLoading {
		t.Fatalf("beginSearch 后 state=%v, want loading", s.searchState)
	}

	// loaded
	s.applySearch(gen, []domain.SearchSong{song("1", "晴天")}, nil)
	if s.searchState != stateLoaded || len(s.results) != 1 {
		t.Fatalf("loaded: state=%v len=%d", s.searchState, len(s.results))
	}
	if s.results[0].Title != "晴天" {
		t.Fatalf("结果标题 = %q", s.results[0].Title)
	}

	// empty：文案含原因+下一步，不写「暂无数据」
	gen = s.beginSearch("找不到的歌")
	s.applySearch(gen, nil, nil)
	if s.searchState != stateEmpty {
		t.Fatalf("empty: state=%v", s.searchState)
	}
	if strings.Contains(s.searchStatus, "暂无数据") || !strings.Contains(s.searchStatus, "换个关键词") {
		t.Fatalf("空态文案不合格：%q", s.searchStatus)
	}

	// error：只给简要原因
	gen = s.beginSearch("出错的歌")
	s.applySearch(gen, nil, errors.New("connection reset by peer\nstack trace"))
	if s.searchState != stateError {
		t.Fatalf("error: state=%v", s.searchState)
	}
	if strings.Contains(s.searchStatus, "stack trace") {
		t.Fatalf("错误文案泄露堆栈：%q", s.searchStatus)
	}
}

func TestSearchDiscardsStaleResponse(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.navigate(pageSearch)

	old := s.beginSearch("旧")
	newer := s.beginSearch("新")
	s.applySearch(old, []domain.SearchSong{song("old", "旧结果")}, nil)
	if s.searchState != stateLoading || len(s.results) != 0 {
		t.Fatalf("旧响应不应生效：state=%v len=%d", s.searchState, len(s.results))
	}
	s.applySearch(newer, []domain.SearchSong{song("new", "新结果")}, nil)
	if s.searchState != stateLoaded || len(s.results) != 1 || s.results[0].Title != "新结果" {
		t.Fatalf("新响应未生效：state=%v results=%+v", s.searchState, s.results)
	}
}

func TestPlaylistSwitchDiscardsStaleResponse(t *testing.T) {
	s := newTestShell(ShellDeps{})
	first := s.beginPlaylist(PlaylistRow{CloudListID: 1, Title: "歌单 A"})
	second := s.beginPlaylist(PlaylistRow{CloudListID: 2, Title: "歌单 B"})
	if s.page != pagePlaylist || s.detailState != stateLoading {
		t.Fatalf("切歌单后 page=%v state=%v", s.page, s.detailState)
	}

	s.applyPlaylist(first, []domain.SearchSong{song("a", "A 曲")}, nil)
	if s.detailState != stateLoading || len(s.detailTracks) != 0 {
		t.Fatalf("旧歌单响应不应覆盖：state=%v tracks=%d", s.detailState, len(s.detailTracks))
	}
	s.applyPlaylist(second, []domain.SearchSong{song("b", "B 曲")}, nil)
	if s.detailState != stateLoaded || len(s.detailTracks) != 1 || s.detailTracks[0].Title != "B 曲" {
		t.Fatalf("新歌单未生效：state=%v tracks=%+v", s.detailState, s.detailTracks)
	}
}

func TestLibrarySortsOwnedBeforeCollected(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	gen := s.libraryGen + 1
	s.libraryGen = gen
	s.applyLibrary(gen, []PlaylistRow{
		{CloudListID: 1, Title: "收藏 A", Kind: "collected"},
		{CloudListID: 2, Title: "自建 B", Kind: "owned"},
		{CloudListID: 3, Title: "自建 C"},
	}, nil)
	if s.libraryState != stateLoaded || len(s.playlists) != 3 {
		t.Fatalf("state=%v len=%d", s.libraryState, len(s.playlists))
	}
	if s.playlists[0].Collected() || s.playlists[1].Collected() {
		t.Fatalf("自建歌单未排在前面：%+v", s.playlists)
	}
	if !s.playlists[2].Collected() {
		t.Fatalf("收藏歌单应排在最后：%+v", s.playlists)
	}
}

func TestPlaylistEmptyCollectedMessage(t *testing.T) {
	s := newTestShell(ShellDeps{})
	gen := s.beginPlaylist(PlaylistRow{CloudListID: 9, Title: "收藏", Kind: "collected"})
	s.applyPlaylist(gen, nil, nil)
	if s.detailState != stateEmpty {
		t.Fatalf("state=%v, want empty", s.detailState)
	}
	// 空态文案由 playlistPage 依据 Collected 生成，这里直接断言判定与原因依据。
	if !s.detailRow.Collected() {
		t.Fatalf("收藏歌单判定丢失")
	}
	if s.detailTracks != nil {
		t.Fatalf("空歌单不应留下曲目")
	}
}

func TestQueueHighlightAndBoundaries(t *testing.T) {
	q := newLocalQueue()
	s := newTestShell(ShellDeps{Queue: q})
	q.Replace([]domain.SearchSong{song("1", "一"), song("2", "二"), song("3", "三")})
	if err := q.SetIndex(0); !err {
		t.Fatalf("SetIndex(0) 失败")
	}
	if s.currentSongID() != "1" || !s.isPlayingID("1") || s.isPlayingID("2") {
		t.Fatalf("当前项高亮判定错误：detailID=%q", s.currentSongID())
	}

	if got, ok := s.selectNext(); !ok || got.ID != "2" {
		t.Fatalf("next = %q,%v", got.ID, ok)
	}
	if got, ok := s.selectNext(); !ok || got.ID != "3" {
		t.Fatalf("next = %q,%v", got.ID, ok)
	}
	if _, ok := s.selectNext(); ok {
		t.Fatalf("队尾不应环绕")
	}
	if q.Index() != 2 {
		t.Fatalf("队尾后索引 = %d, want 2", q.Index())
	}

	if got, ok := s.selectPrev(); !ok || got.ID != "2" {
		t.Fatalf("prev = %q,%v", got.ID, ok)
	}
	if got, ok := s.selectPrev(); !ok || got.ID != "1" {
		t.Fatalf("prev = %q,%v", got.ID, ok)
	}
	if _, ok := s.selectPrev(); ok {
		t.Fatalf("队首不应环绕")
	}
	if q.Index() != 0 {
		t.Fatalf("队首后索引 = %d, want 0", q.Index())
	}
}

func TestQueueOnChangeOnlyRequestsRefresh(t *testing.T) {
	q := newLocalQueue()
	var calls int
	_ = newTestShell(ShellDeps{Queue: q, Update: func(fn func()) {
		calls++
		fn()
	}})
	if calls != 0 {
		t.Fatalf("构造时不应触发重绘：%d", calls)
	}
	q.Append(song("1", "一"))
	if calls != 1 {
		t.Fatalf("队列变更应只触发一次重绘：%d", calls)
	}
}

func TestJumpQueuePlaysSelectedItem(t *testing.T) {
	q := newLocalQueue(song("1", "一"), song("2", "二"), song("3", "三"))
	s := newTestShell(ShellDeps{Queue: q})
	s.jumpQueue(2)
	if q.Index() != 2 || !s.hasPlaying || s.nowPlaying.ID != "3" {
		t.Fatalf("跳转后 index=%d playing=%v now=%q", q.Index(), s.hasPlaying, s.nowPlaying.ID)
	}
}

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "0:00"},
		{5 * time.Second, "0:05"},
		{65 * time.Second, "1:05"},
		{time.Hour + 2*time.Minute + 3*time.Second, "62:03"},
		{-3 * time.Second, "0:00"},
	}
	for _, c := range cases {
		if got := formatDuration(c.d); got != c.want {
			t.Errorf("formatDuration(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestLoginStateMachine(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.loginGen++
	gen := s.loginGen

	s.applyLoginStart(gen, "qr-key", nil)
	if s.login != loginWaiting || s.loginKey != "qr-key" {
		t.Fatalf("start: state=%v key=%q", s.login, s.loginKey)
	}

	s.applyLoginPoll(gen, domain.QrLoginStatus{State: domain.QrStateScanned}, nil)
	if s.login != loginScanned {
		t.Fatalf("scanned: state=%v", s.login)
	}

	// 网络抖动不结束等待
	s.applyLoginPoll(gen, domain.QrLoginStatus{}, errors.New("timeout"))
	if s.login != loginScanned || !strings.Contains(s.loginStatus, "自动重试") {
		t.Fatalf("transient error: state=%v status=%q", s.login, s.loginStatus)
	}

	auth := &domain.QrAuthorization{UserID: 7, Token: "secret", Nickname: "阿林"}
	s.applyLoginPoll(gen, domain.QrLoginStatus{
		State: domain.QrStateAuthorized, Authorization: auth,
	}, nil)
	if s.login != loginAuthorized || !s.loggedIn || s.nickname != "阿林" {
		t.Fatalf("authorized: state=%v loggedIn=%v nick=%q", s.login, s.loggedIn, s.nickname)
	}
	if s.libraryState != stateIdle {
		t.Fatalf("登录后歌单应标记为待重载：%v", s.libraryState)
	}
}

func TestLoginExpired(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.loginGen++
	gen := s.loginGen
	s.applyLoginStart(gen, "k", nil)
	s.applyLoginPoll(gen, domain.QrLoginStatus{State: domain.QrStateExpired}, nil)
	if s.login != loginExpired || !strings.Contains(s.loginStatus, "过期") {
		t.Fatalf("expired: state=%v status=%q", s.login, s.loginStatus)
	}
}

func TestLoginStaleGenerationIgnored(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.loginGen++
	old := s.loginGen
	s.loginGen++
	if s.loginGen == old {
		t.Fatal("generation 未递增")
	}
	s.applyLoginStart(old, "old-key", nil)
	if s.login != loginClosed || s.loginKey != "" {
		t.Fatalf("旧二维码结果不应生效：state=%v key=%q", s.login, s.loginKey)
	}
}

func TestCoverCacheLoadsOnceAndScales(t *testing.T) {
	var calls int32
	data := testPNG(t, 600, 400)
	cc := newCoverCache(func(ctx context.Context, url string) ([]byte, error) {
		atomic.AddInt32(&calls, 1)
		return data, nil
	}, func(fn func()) { fn() })

	cc.request("https://example.invalid/cover.png")
	deadline := time.Now().Add(2 * time.Second)
	for cc.get("https://example.invalid/cover.png") == nil && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	bm := cc.get("https://example.invalid/cover.png")
	if bm == nil {
		t.Fatal("封面未写入缓存")
	}
	w, h := bm.Size()
	if w > coverMaxSide || h > coverMaxSide {
		t.Fatalf("封面未缩放到 %dpx 内：%dx%d", coverMaxSide, w, h)
	}
	cc.request("https://example.invalid/cover.png")
	time.Sleep(10 * time.Millisecond)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("同一 URL 应只下载一次，实际 %d 次", got)
	}
	// 主色随缓存条目一起算好：彩色渐变图应能取到主色（具体色相由图片决定）。
	accent, ok := cc.accent("https://example.invalid/cover.png")
	if !ok {
		t.Fatal("彩色封面应能取到主色")
	}
	if accent.A != 255 || (accent.R == accent.G && accent.G == accent.B) {
		t.Fatalf("主色应是不透明的有色值，得到 %+v", accent)
	}
	if _, ok := cc.accent("https://example.invalid/missing.png"); ok {
		t.Fatal("未缓存的 URL 不应有主色")
	}
}

// TestCoverCacheBacksOffAfterFailure：失败封面在退避期内不再重试，
// 退避过期后才允许再试（防止占位封面每帧重发请求）。
func TestCoverCacheBacksOffAfterFailure(t *testing.T) {
	var calls int32
	cc := newCoverCache(func(ctx context.Context, url string) ([]byte, error) {
		atomic.AddInt32(&calls, 1)
		return nil, errors.New("boom")
	}, func(fn func()) { fn() })

	url := "https://example.invalid/broken.png"
	cc.load(context.Background(), url)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("首次加载应请求一次，实际 %d", got)
	}
	cc.request(url)
	time.Sleep(20 * time.Millisecond)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("退避期内不应重试，实际 %d 次", got)
	}

	// 把失败时间推到退避期之前，下一次 request 应重新尝试。
	cc.mu.Lock()
	cc.failed[url] = time.Now().Add(-2 * coverRetryAfter)
	cc.mu.Unlock()
	cc.request(url)
	deadline := time.Now().Add(time.Second)
	for atomic.LoadInt32(&calls) < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("退避过期后应重试一次，实际 %d 次", got)
	}
}

func TestDecodeDataURLBitmap(t *testing.T) {
	raw := testPNG(t, 20, 10)
	url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
	bm, err := decodeDataURLBitmap(url)
	if err != nil {
		t.Fatalf("解码 data URL 失败: %v", err)
	}
	if w, h := bm.Size(); w <= 0 || h <= 0 {
		t.Fatalf("二维码尺寸异常：%dx%d", w, h)
	}

	for _, bad := range []string{"", "http://example/x.png", "data:image/png,"} {
		if _, err := decodeDataURLBitmap(bad); err == nil {
			t.Errorf("应拒绝 %q", bad)
		}
	}
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// ---------------- 渲染冒烟（Tester，不依赖网络/声卡） ----------------

func TestShellRenderSmoke(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	if !tt.HasText("EchoMusic") {
		t.Fatal("侧栏应用名未渲染")
	}
	if !tt.HasText("扫码登录") {
		t.Fatal("未登录时应显示扫码登录入口")
	}
	if !tt.HasText("排行榜") || !tt.HasText("每日推荐") || !tt.HasText("推荐歌单") {
		t.Fatal("发现页三个区块未渲染")
	}
	if !tt.HasText("新歌") || !tt.HasText("新碟") {
		t.Fatal("发现页「新歌」「新碟」两个区块未渲染")
	}
	if !tt.HasText("未接入") {
		t.Fatal("nil 依赖应显示「未接入」，而不是空白或 panic")
	}

	// 旧侧栏入口已移出侧栏；经 Ctrl+K 命令面板仍可到达（不删功能）。
	s.openCommandPalette()
	s.cmdQuery = "我的歌单"
	tt.Frame()
	if err := tt.Click("我的歌单"); err != nil {
		t.Fatalf("命令面板「我的歌单」失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("我的歌单") {
		t.Fatal("我的页未渲染")
	}

	s.openCommandPalette()
	s.cmdQuery = "搜索"
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("命令面板「搜索」失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("搜索歌曲") || !tt.HasText("搜索关键词") {
		t.Fatal("搜索页未渲染")
	}
}

func TestShellButtonsOpenDrawerLyricsAndLogin(t *testing.T) {
	q := newLocalQueue(song("1", "晴天"), song("2", "夜曲"))
	s := newTestShell(ShellDeps{Queue: q})
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	if err := tt.Click("队列 (2)"); err != nil {
		t.Fatalf("点击队列按钮失败: %v", err)
	}
	tt.Frame()
	if !s.queueOpen || !tt.HasText("播放队列 (2)") {
		t.Fatalf("队列抽屉未打开：open=%v", s.queueOpen)
	}

	s.queueOpen = false
	tt.Frame()
	if err := tt.Click("歌词"); err != nil {
		t.Fatalf("点击歌词按钮失败: %v", err)
	}
	tt.Frame()
	if !s.lyricsOpen || !tt.HasText("未接入歌词服务") {
		t.Fatalf("歌词面板未打开：open=%v state=%v", s.lyricsOpen, s.lyricsState)
	}

	s.lyricsOpen = false
	tt.Frame()
	if err := tt.Click("扫码登录"); err != nil {
		t.Fatalf("点击扫码登录失败: %v", err)
	}
	tt.Frame()
	if !s.loginOpen || s.login != loginUnavailable {
		t.Fatalf("登录遮罩未打开：open=%v state=%v", s.loginOpen, s.login)
	}
}

func TestShellRendersAtMinimumWindow(t *testing.T) {
	s := newTestShell(ShellDeps{Queue: newLocalQueue(song("1", "晴天"))})
	s.loginOpen = true
	s.login = loginWaiting
	s.loginStatus = "等待扫码…请用酷狗 App 扫描二维码"
	tt := ui.NewTester(ShellView(s), 640, 480)
	tt.Frame()
	if !tt.HasText("发现") || !tt.HasText("等待扫码") {
		t.Fatal("最小窗口下外壳/登录遮罩未渲染")
	}
}

func TestShellRenderQueueDrawerAndLoginOverlay(t *testing.T) {
	q := newLocalQueue(song("1", "晴天"), song("2", "夜曲"))
	s := newTestShell(ShellDeps{Queue: q})
	s.queueOpen = true
	s.loginOpen = true
	s.login = loginWaiting
	s.loginStatus = "等待扫码…请用酷狗 App 扫描二维码"

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("播放队列 (2)") {
		t.Fatal("队列抽屉未渲染")
	}
	if !tt.HasText("晴天") {
		t.Fatal("队列条目未渲染")
	}
	if !tt.HasText("等待扫码") {
		t.Fatal("登录遮罩状态文案未渲染")
	}
}

// 走一遍「搜索→点结果」：行点击后结果进入队列并成为当前项。
func TestShellClickSearchRowPlays(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.query = "晴天"
	s.results = mapRows([]domain.SearchSong{song("1", "晴天")})
	s.searchState = stateLoaded
	s.searchStatus = "找到 1 首，点一行播放"

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	// 行内歌手名/专辑名现在各自可点；点标题这类非链接文字仍按整行播放。
	if err := tt.Click("晴天"); err != nil {
		t.Fatalf("点击搜索结果失败: %v", err)
	}
	tt.Frame()
	if s.queue.Len() != 1 || s.queue.Index() != 0 {
		t.Fatalf("结果未进入队列：len=%d idx=%d", s.queue.Len(), s.queue.Index())
	}
	if !s.hasPlaying || s.nowPlaying.ID != "1" {
		t.Fatalf("点行后当前项 = %+v", s.nowPlaying)
	}
}

// 歌单详情点第 3 首：队列从第 3 首开始，索引为 2。
func TestShellClickThirdPlaylistTrack(t *testing.T) {
	rows := []SearchRow{
		rowOfSong(song("1", "一")),
		rowOfSong(song("2", "二")),
		rowOfSong(song("3", "三")),
	}
	s := newTestShell(ShellDeps{})
	s.page = pagePlaylist
	s.detailRow = PlaylistRow{CloudListID: 42, Title: "测试歌单", SongCount: 3}
	s.detailTracks = rows
	s.detailState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("3. 三  ·  歌手"); err != nil {
		t.Fatalf("点击第 3 首失败: %v", err)
	}
	tt.Frame()
	if s.queue.Len() != 3 || s.queue.Index() != 2 {
		t.Fatalf("队列状态：len=%d idx=%d", s.queue.Len(), s.queue.Index())
	}
	if !s.hasPlaying || s.nowPlaying.ID != "3" {
		t.Fatalf("当前项 = %+v, want 第 3 首", s.nowPlaying)
	}
}

func rowOfSong(s domain.SearchSong) SearchRow {
	return mapRows([]domain.SearchSong{s})[0]
}
