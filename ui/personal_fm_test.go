package ui

// 私人 FM 页的状态机与帧测试（ui.NewTester，无窗口、无网络）。
//
// 后台加载走 deps.Update 收集器，由测试线程执行；按钮点击这类同步路径用默认
// 直接执行即可（没有后台 goroutine 改 Shell 状态）。反馈（不喜欢）本身在后台
// goroutine 里调 deps.PersonalFMGarbage，用带缓冲 channel 收集并等待。

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func fmTrack(id, title, mark string) FMTrack {
	return FMTrack{Song: song(id, title), Mark: mark}
}

// TestPersonalFMPageStates 验证 idle→loading→loaded/empty/error 三态落点。
func TestPersonalFMPageStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true

	// 成功：进入 loaded，定位第一首并播放。
	s.fmGen++
	gen := s.fmGen
	s.applyPersonalFM(gen, []FMTrack{fmTrack("1", "晴天", "mk1"), fmTrack("2", "夜曲", "mk2")}, nil)
	if s.fmState != stateLoaded || len(s.fmTracks) != 2 || s.fmIndex != 0 {
		t.Fatalf("loaded: state=%v len=%d idx=%d", s.fmState, len(s.fmTracks), s.fmIndex)
	}
	if !s.hasPlaying || s.nowPlaying.ID != "1" {
		t.Fatalf("加载后应播放第一首：hasPlaying=%v now=%q", s.hasPlaying, s.nowPlaying.ID)
	}

	// 空结果。
	s.fmGen++
	s.applyPersonalFM(s.fmGen, nil, nil)
	if s.fmState != stateEmpty || s.fmTracks != nil {
		t.Fatalf("empty: state=%v tracks=%v", s.fmState, s.fmTracks)
	}

	// 错误：只留简要原因，不泄露堆栈。
	s.fmGen++
	s.applyPersonalFM(s.fmGen, nil, errors.New("connection reset\nstack trace"))
	if s.fmState != stateError {
		t.Fatalf("error: state=%v", s.fmState)
	}
	if strings.Contains(s.fmErr, "stack trace") {
		t.Fatalf("错误文案泄露堆栈：%q", s.fmErr)
	}
}

// TestPersonalFMStaleResponseIgnored 旧代号的响应不得覆盖新结果。
func TestPersonalFMStaleResponseIgnored(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	old := s.fmGen + 1
	s.fmGen = old + 1 // 新请求已递增
	s.applyPersonalFM(old, []FMTrack{fmTrack("x", "旧", "")}, nil)
	if s.fmState == stateLoaded || len(s.fmTracks) != 0 {
		t.Fatalf("旧响应不应生效：state=%v len=%d", s.fmState, len(s.fmTracks))
	}
}

// TestPersonalFMNextPrevAndDislike 验证上一首/下一首边界与不喜欢换歌。
func TestPersonalFMNextPrevAndDislike(t *testing.T) {
	garbageCh := make(chan FMTrack, 4)
	s := newTestShell(ShellDeps{
		PersonalFMGarbage: func(ctx context.Context, track FMTrack, playtimeMS uint64) error {
			garbageCh <- track
			return nil
		},
	})
	s.loggedIn = true
	s.fmGen++
	s.applyPersonalFM(s.fmGen, []FMTrack{
		fmTrack("1", "一", "m1"),
		fmTrack("2", "二", "m2"),
		fmTrack("3", "三", "m3"),
	}, nil)

	// 下一首。
	s.fmNext()
	if s.fmIndex != 1 || s.nowPlaying.ID != "2" {
		t.Fatalf("下一首：idx=%d now=%q", s.fmIndex, s.nowPlaying.ID)
	}
	// 上一首。
	s.fmPrev()
	if s.fmIndex != 0 || s.nowPlaying.ID != "1" {
		t.Fatalf("上一首：idx=%d now=%q", s.fmIndex, s.nowPlaying.ID)
	}
	// 第一首再上一首：只提示，不移动。
	s.fmPrev()
	if s.fmIndex != 0 || !strings.Contains(s.notice, "第一首") {
		t.Fatalf("队首：idx=%d notice=%q", s.fmIndex, s.notice)
	}

	// 不喜欢：反馈当前曲目（ID=1）并换到下一首。
	s.fmDislike()
	select {
	case got := <-garbageCh:
		if got.Song.ID != "1" || got.Mark != "m1" {
			t.Fatalf("反馈曲目不符: %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("不喜欢未触发反馈")
	}
	if s.fmIndex != 1 || s.nowPlaying.ID != "2" {
		t.Fatalf("不喜欢后应换到下一首：idx=%d now=%q", s.fmIndex, s.nowPlaying.ID)
	}
}

// TestPersonalFMDislikeAtEndLoadsMore 末尾不喜欢应补充一批并继续播放。
func TestPersonalFMDislikeAtEndLoadsMore(t *testing.T) {
	up := newUpdates()
	var calls int
	s := newTestShell(ShellDeps{
		Update: up.send,
		PersonalFMNext: func(ctx context.Context) ([]FMTrack, error) {
			calls++
			return []FMTrack{fmTrack("1", "重复", ""), fmTrack("9", "新歌", "mk9")}, nil
		},
	})
	s.loggedIn = true
	// 直接摆成「已加载一首、位于末尾」，避免触发初次加载的 goroutine。
	s.fmState = stateLoaded
	s.fmTracks = []FMTrack{fmTrack("1", "旧歌", "")}
	s.fmIndex = 0

	s.fmDislike()  // 末尾 → 补充加载
	up.flush(t, 1) // applyMoreFM
	if calls != 1 {
		t.Fatalf("末尾应补充加载一次，实际 %d", calls)
	}
	if len(s.fmTracks) != 2 {
		t.Fatalf("应按 ID 去重后追加：len=%d tracks=%+v", len(s.fmTracks), s.fmTracks)
	}
	if s.fmTracks[1].Song.ID != "9" || s.fmIndex != 1 || s.nowPlaying.ID != "9" {
		t.Fatalf("应从新歌继续：tracks=%+v idx=%d now=%q", s.fmTracks, s.fmIndex, s.nowPlaying.ID)
	}
}

// TestPersonalFMUnloggedShowsGuidance 未登录时给登录引导，不显示加载/错误。
func TestPersonalFMUnloggedShowsGuidance(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pagePersonalFM
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("私人 FM 需要登录") {
		t.Fatalf("未登录应显示引导：%q", tt.Texts())
	}
	if tt.HasText("加载中") || tt.HasText("加载失败") {
		t.Fatal("未登录不应显示加载/错误态")
	}
	if err := tt.Click("扫码登录"); err != nil {
		t.Fatalf("点击扫码登录失败: %v", err)
	}
	tt.Frame()
	if !s.loginOpen {
		t.Fatal("点击扫码登录应打开登录遮罩")
	}
}

// TestPersonalFMRenderLoadedAndDislike 帧测试：大封面/歌名歌手/三操作，点不喜欢换歌。
func TestPersonalFMRenderLoadedAndDislike(t *testing.T) {
	garbageCh := make(chan FMTrack, 2)
	s := newTestShell(ShellDeps{
		PersonalFMGarbage: func(ctx context.Context, track FMTrack, playtimeMS uint64) error {
			garbageCh <- track
			return nil
		},
	})
	s.loggedIn = true
	s.page = pagePersonalFM
	s.fmState = stateLoaded
	s.fmTracks = []FMTrack{fmTrack("1", "晴天", "m1"), fmTrack("2", "夜曲", "m2")}
	s.fmIndex = 0

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, want := range []string{"私人 FM", "晴天", "歌手", "上一首", "不喜欢", "下一首"} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q：%q", want, tt.Texts())
		}
	}

	if err := tt.Click("不喜欢"); err != nil {
		t.Fatalf("点击不喜欢失败: %v", err)
	}
	select {
	case got := <-garbageCh:
		if got.Song.ID != "1" {
			t.Fatalf("反馈曲目应为第一首: %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("不喜欢未触发反馈")
	}
	if s.fmIndex != 1 || s.nowPlaying.ID != "2" {
		t.Fatalf("不喜欢后 idx=%d now=%q", s.fmIndex, s.nowPlaying.ID)
	}
	tt.Frame()
	if !tt.HasText("夜曲") {
		t.Fatalf("换歌后未渲染新曲：%q", tt.Texts())
	}
}

// TestPersonalFMRenderStates 帧测试：加载/错误/空三态文案。
func TestPersonalFMRenderStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pagePersonalFM
	tt := ui.NewTester(ShellView(s), 960, 640)

	s.fmState = stateLoading
	tt.Frame()
	if !tt.HasText("私人 FM 加载中") {
		t.Fatalf("加载态未渲染：%q", tt.Texts())
	}

	s.fmState = stateError
	s.fmErr = "timeout"
	tt.Frame()
	if !tt.HasText("私人 FM 加载失败") {
		t.Fatalf("错误态未渲染：%q", tt.Texts())
	}

	s.fmState = stateEmpty
	tt.Frame()
	if !tt.HasText("暂时没有推荐内容") {
		t.Fatalf("空态未渲染：%q", tt.Texts())
	}
}

// TestPersonalFMUnavailable 依赖未接线时显示「未接入」。
func TestPersonalFMUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pagePersonalFM
	s.fmState = stateUnavailable
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("未接入私人 FM 服务") {
		t.Fatalf("未接线未渲染：%q", tt.Texts())
	}
}
