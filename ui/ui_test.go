package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/player"
)

// 假播放器：记录调用，不碰真实音频/网络。
type fakePlayer struct {
	opened   []player.Source
	play     int
	pause    int
	stop     int
	volume   float64
	playing  bool
	position time.Duration
	duration time.Duration
	openErr  error
}

func (f *fakePlayer) Open(_ context.Context, src player.Source) error {
	if f.openErr != nil {
		return f.openErr
	}
	f.opened = append(f.opened, src)
	return nil
}
func (f *fakePlayer) Play()                 { f.play++; f.playing = true }
func (f *fakePlayer) Pause()                { f.pause++; f.playing = false }
func (f *fakePlayer) Stop()                 { f.stop++; f.playing = false }
func (f *fakePlayer) Playing() bool         { return f.playing }
func (f *fakePlayer) SetVolume(v float64)   { f.volume = v }
func (f *fakePlayer) Position() time.Duration { return f.position }
func (f *fakePlayer) Duration() time.Duration { return f.duration }

func song(title string) domain.SearchSong {
	album := "专辑-" + title
	dur := uint64(269000)
	return domain.SearchSong{
		SongSummary: domain.SongSummary{
			ID: "id-" + title, Title: title,
			Artists:    []domain.ArtistRef{{ID: ptrU(3520), Name: "周杰伦"}},
			AlbumTitle: &album, DurationMS: &dur,
		},
	}
}

func ptrU(v uint64) *uint64 { return &v }

// 输入歌名 + 回车 → 假 search 被调用 → 结果列表出现。
func TestSearchEnterShowsResults(t *testing.T) {
	var searched []string
	fakeP := &fakePlayer{}
	a := New(
		func(_ context.Context, kw string) ([]domain.SearchSong, error) {
			searched = append(searched, kw)
			return []domain.SearchSong{song("晴天"), song("稻香")}, nil
		},
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) {
			return player.Source{URL: "http://fixture"}, nil
		},
		fakeP, nil,
	)
	tt := ui.NewTester(AppView(a), 480, 360)
	if !tt.HasText("输入歌名") {
		t.Fatalf("initial hint missing: %q", tt.Texts())
	}
	tt.Click("搜索关键词")
	tt.Type("晴天")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(searched) == 0 || searched[0] != "晴天" {
		t.Fatalf("search called with %v", searched)
	}
	if a.state != stateLoaded || len(a.Results) != 2 {
		t.Fatalf("state=%d results=%d", a.state, len(a.Results))
	}
	if !tt.HasText("晴天") || !tt.HasText("稻香") {
		t.Fatalf("result rows missing: %q", tt.Texts())
	}
	if !tt.HasText("周杰伦") || !tt.HasText("4:29") {
		t.Fatalf("artist/duration missing: %q", tt.Texts())
	}
}

// 空结果 → 空态文案（含原因 + 下一步），不写「暂无数据」。
func TestSearchEmptyState(t *testing.T) {
	a := New(
		func(_ context.Context, _ string) ([]domain.SearchSong, error) { return nil, nil },
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) { return player.Source{}, nil },
		&fakePlayer{}, nil,
	)
	tt := ui.NewTester(AppView(a), 480, 360)
	tt.Click("搜索关键词")
	tt.Type("冷门歌")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.state != stateEmpty {
		t.Fatalf("state = %d", a.state)
	}
	if !tt.HasText("没找到《冷门歌》") || !tt.HasText("换个关键词") {
		t.Fatalf("empty hint missing: %q", tt.Texts())
	}
	if strings.Contains(strings.Join(tt.Texts(), " "), "暂无数据") {
		t.Fatal("must not say 暂无数据")
	}
}

// search 返回错误 → 错误态文案，且不含堆栈。
func TestSearchErrorState(t *testing.T) {
	a := New(
		func(_ context.Context, _ string) ([]domain.SearchSong, error) {
			return nil, errors.New("network timeout\n  at line1\n  at line2\n goroutine stack")
		},
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) { return player.Source{}, nil },
		&fakePlayer{}, nil,
	)
	tt := ui.NewTester(AppView(a), 480, 360)
	tt.Click("搜索关键词")
	tt.Type("任意")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.state != stateError {
		t.Fatalf("state = %d", a.state)
	}
	text := strings.Join(tt.Texts(), " ")
	if !strings.Contains(text, "搜索失败") || !strings.Contains(text, "network timeout") {
		t.Fatalf("error hint missing: %q", text)
	}
	for _, secret := range []string{"at line1", "goroutine stack"} {
		if strings.Contains(text, secret) {
			t.Fatalf("UI leaked stack %q: %q", secret, text)
		}
	}
}

// 点结果行 → 假 resolve + 假 player.Open/Play 被调用。
func TestClickRowResolvesAndPlays(t *testing.T) {
	fakeP := &fakePlayer{}
	resolved := 0
	a := New(
		func(_ context.Context, _ string) ([]domain.SearchSong, error) {
			return []domain.SearchSong{song("晴天")}, nil
		},
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) {
			resolved++
			return player.Source{URL: "http://fixture/audio", Headers: map[string]string{"A": "B"}}, nil
		},
		fakeP, nil,
	)
	tt := ui.NewTester(AppView(a), 480, 360)
	tt.Click("搜索关键词")
	tt.Type("晴天")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if err := tt.Click("晴天  ·  周杰伦  ·  专辑-晴天  ·  4:29"); err != nil {
		t.Fatalf("click row: %v (texts %q)", err, tt.Texts())
	}
	tt.Frame()
	if resolved != 1 {
		t.Fatalf("resolve calls = %d", resolved)
	}
	if len(fakeP.opened) != 1 {
		t.Fatalf("player.Open calls = %d", len(fakeP.opened))
	}
	if fakeP.play != 1 {
		t.Fatalf("player.Play calls = %d", fakeP.play)
	}
	if !tt.HasText("正在播放：晴天") {
		t.Fatalf("now-playing hint missing: %q", tt.Texts())
	}
}

// 播放/暂停/停止按钮行为。
func TestPlaybackControls(t *testing.T) {
	fakeP := &fakePlayer{}
	a := New(
		func(_ context.Context, _ string) ([]domain.SearchSong, error) { return nil, nil },
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) { return player.Source{}, nil },
		fakeP, nil,
	)
	tt := ui.NewTester(AppView(a), 480, 360)
	if err := tt.Click("播放/暂停"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if fakeP.play != 1 || !tt.HasText("正在播放") {
		t.Fatalf("after first play: play=%d texts=%q", fakeP.play, tt.Texts())
	}
	if err := tt.Click("播放/暂停"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if fakeP.pause != 1 || !tt.HasText("已暂停") {
		t.Fatalf("after pause: pause=%d texts=%q", fakeP.pause, tt.Texts())
	}
	if err := tt.Click("停止"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if fakeP.stop != 1 || !tt.HasText("已停止") {
		t.Fatalf("after stop: stop=%d texts=%q", fakeP.stop, tt.Texts())
	}
}

// 还没搜 / 加载中 / 已加载为空 / 出错 四态文案各异；空 slice 初值不是加载完成。
func TestFourStates(t *testing.T) {
	// idle
	a := New(
		func(_ context.Context, _ string) ([]domain.SearchSong, error) { return nil, nil },
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) { return player.Source{}, nil },
		&fakePlayer{}, nil,
	)
	if a.state != stateIdle || len(a.Results) != 0 {
		t.Fatalf("idle state wrong: %d", a.state)
	}
	// loading 通过阻塞式 search 观察：在 search 内断言状态已置 loading。
	a.search = func(_ context.Context, _ string) ([]domain.SearchSong, error) {
		if a.state != stateLoading || a.Status != "搜索中…" {
			t.Errorf("during search: state=%d status=%q", a.state, a.Status)
		}
		return nil, nil
	}
	tt := ui.NewTester(AppView(a), 480, 360)
	tt.Click("搜索关键词")
	tt.Type("x")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.state != stateEmpty {
		t.Fatalf("empty state after blocked search: %d", a.state)
	}
}

// 空关键词不调用 search。
func TestEmptyKeywordDoesNotSearch(t *testing.T) {
	calls := 0
	a := New(
		func(_ context.Context, _ string) ([]domain.SearchSong, error) { calls++; return nil, nil },
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) { return player.Source{}, nil },
		&fakePlayer{}, nil,
	)
	tt := ui.NewTester(AppView(a), 480, 360)
	tt.Click("搜索关键词")
	tt.Type("   ")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if calls != 0 {
		t.Fatalf("search called %d times for blank keyword", calls)
	}
	if !tt.HasText("请输入歌名") {
		t.Fatalf("blank hint missing: %q", tt.Texts())
	}
}

// 音量滑杆：拖动后播放器音量随之变化（MyGo Slider 用方向键调整）。
func TestVolumeSlider(t *testing.T) {
	fakeP := &fakePlayer{volume: 1}
	a := New(
		func(_ context.Context, _ string) ([]domain.SearchSong, error) { return nil, nil },
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) { return player.Source{}, nil },
		fakeP, nil,
	)
	tt := ui.NewTester(AppView(a), 480, 360)
	// 点击滑杆左端设为接近 0，再按 Home 精确设为 0。
	tt.Click("音量")
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if fakeP.volume != 0 {
		t.Fatalf("volume after slider Home = %v, want 0", fakeP.volume)
	}
}

// updater 钩子被调用（真实窗口接线用 win.Update 替换）。
func TestUpdateHookCalled(t *testing.T) {
	updates := 0
	a := New(
		func(_ context.Context, _ string) ([]domain.SearchSong, error) { return nil, nil },
		func(_ context.Context, _ domain.SearchSong) (player.Source, error) { return player.Source{}, nil },
		&fakePlayer{}, func(fn func()) { updates++; fn() },
	)
	tt := ui.NewTester(AppView(a), 480, 360)
	tt.Click("搜索关键词")
	tt.Type("x")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if updates == 0 {
		t.Fatal("update hook never called")
	}
}
