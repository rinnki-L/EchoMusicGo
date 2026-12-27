package ui

// 音效广场页三态与卡片映射的帧测试（ui.NewTester，无窗口、无网络）。

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestEffectSourceLabelAndUserText(t *testing.T) {
	cases := map[string]string{"artist": "歌手音效", "headphone": "耳机音效", "market": "音效市场", "?": "音效"}
	for src, want := range cases {
		if got := effectSourceLabel(src); got != want {
			t.Fatalf("source %q => %q want %q", src, got, want)
		}
	}
	if effectUserText(999) != "999 人使用" {
		t.Fatalf("user text small: %q", effectUserText(999))
	}
	if effectUserText(12345) != "1.2 万人使用" {
		t.Fatalf("user text mid: %q", effectUserText(12345))
	}
	if effectUserText(234000) != "23 万人使用" {
		t.Fatalf("user text big: %q", effectUserText(234000))
	}
}

func TestEffectsPageCategoryTabsAndStates(t *testing.T) {
	// 分类页签总在。
	tab := newTestShell(ShellDeps{})
	tab.page = pageEffects
	tab.effFilesState = stateUnavailable
	tt := ui.NewTester(ShellView(tab), 1000, 700)
	tt.Frame()
	for _, want := range []string{"音效广场", "歌手音效", "耳机专属", "音效市场"} {
		if !tt.HasText(want) {
			t.Fatalf("缺少分类页签 %q：%q", want, tt.Texts())
		}
	}

	// loading
	loading := newTestShell(ShellDeps{})
	loading.page = pageEffects
	loading.effCategory = 0
	loading.effArtist.reset(stateLoading)
	loading.effFilesState = stateEmpty
	tt = ui.NewTester(ShellView(loading), 1000, 700)
	tt.Frame()
	if !tt.HasText("音效加载中") {
		t.Fatalf("loading 未显示：%q", tt.Texts())
	}

	// empty
	empty := newTestShell(ShellDeps{})
	empty.page = pageEffects
	empty.effArtist.reset(stateLoaded)
	empty.effArtist.rows = nil
	empty.effArtist.reset(stateEmpty)
	empty.effFilesState = stateEmpty
	tt = ui.NewTester(ShellView(empty), 1000, 700)
	tt.Frame()
	if !tt.HasText("还没有音效") {
		t.Fatalf("empty 文案缺失：%q", tt.Texts())
	}

	// error：只给简要原因，不显示「暂无数据」。
	errored := newTestShell(ShellDeps{})
	errored.page = pageEffects
	errored.effArtist.reset(stateError)
	errored.effArtist.err = "网络连接失败"
	errored.effFilesState = stateEmpty
	tt = ui.NewTester(ShellView(errored), 1000, 700)
	tt.Frame()
	if !tt.HasText("音效加载失败") || !tt.HasText("网络连接失败") {
		t.Fatalf("error 文案缺失：%q", tt.Texts())
	}
	if tt.HasText("暂无数据") {
		t.Fatalf("错误态不应显示「暂无数据」：%q", tt.Texts())
	}
}

func TestEffectsLoadedRowsShowNameAndDownload(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageEffects
	s.effCategory = 0
	n := uint64(1)
	s.effArtist.reset(stateLoaded)
	s.effArtist.rows = []EffectRow{{ID: 9, Name: "现场人声", Source: "artist", UserCount: &n}}
	s.effArtist.state = stateLoaded
	s.effFilesState = stateEmpty
	// 有下载能力时才显示「下载」按钮。
	s.deps.EffectsDownload = func(ctx context.Context, req EffectDownloadRow) (EffectFileRow, error) {
		return EffectFileRow{}, nil
	}
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("现场人声") || !tt.HasText("下载") {
		t.Fatalf("已加载卡片缺少名称/下载：%q", tt.Texts())
	}
}

func TestEffectBrandSectionShowsBrands(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageEffects
	s.effCategory = 1
	mc := uint64(8)
	s.effBrands.reset(stateLoaded)
	s.effBrands.rows = []EffectBrandRow{{ID: 77, Name: "Sony", ModelCount: &mc}}
	s.effBrands.state = stateLoaded
	s.effFilesState = stateEmpty
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("按品牌查找") || !tt.HasText("Sony · 8 款") {
		t.Fatalf("品牌区块缺失：%q", tt.Texts())
	}
}

func TestDownloadedEffectIDs(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.effFiles = []EffectFileRow{{ID: 1}, {ID: 2}}
	ids := s.downloadedEffectIDs()
	if !ids[1] || !ids[2] || ids[3] {
		t.Fatalf("ids=%v", ids)
	}
}

func TestDownloadedEffectShowsApplyHonestPrompt(t *testing.T) {
	s := newTestShell(ShellDeps{EffectsApplyImpulse: func(string, float64) error { return nil }})
	s.page = pageEffects
	s.effCategory = 0
	s.effArtist.reset(stateLoaded)
	s.effArtist.rows = []EffectRow{{ID: 9, Name: "现场人声", Source: "artist"}}
	s.effArtist.state = stateLoaded
	s.effFiles = []EffectFileRow{{ID: 9, Name: "现场人声", Source: "artist", SizeBytes: 1024}}
	s.effFilesState = stateLoaded
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("已下载") || !tt.HasText("试听/应用") {
		t.Fatalf("已下载卡应显示「已下载 / 试听/应用」：%q", tt.Texts())
	}
	// 只有本地文件记录、没有 .irs/.wav 路径（只有 VPF）：诚实提示不支持，不假装生效。
	s.applyEffectImpulse(EffectRow{ID: 9, Name: "现场人声", Source: "artist"})
	if !strings.Contains(s.notice, "VPF") {
		t.Fatalf("VPF-only 应用提示不符：%q", s.notice)
	}
	if s.effAppliedID != 0 {
		t.Fatalf("VPF-only 不应标记为已应用，实际 %d", s.effAppliedID)
	}
}

// 有 .irs/.wav 路径时应用成功：调用 dep、标记已应用、给出提示。
func TestApplyEffectImpulseSuccess(t *testing.T) {
	var gotPath string
	var gotMix float64
	s := newTestShell(ShellDeps{EffectsApplyImpulse: func(p string, m float64) error {
		gotPath, gotMix = p, m
		return nil
	}})
	s.effImpulseMix = 0.6
	s.effFiles = []EffectFileRow{{ID: 7, Name: "耳机", SoundPath: "/tmp/a.irs"}}
	s.applyEffectImpulse(EffectRow{ID: 7, Name: "耳机"})
	// applyEffectImpulse 在 goroutine 里调用 dep；等它跑完。
	for i := 0; i < 100 && s.effAppliedID != 0 && gotPath == ""; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if gotPath != "/tmp/a.irs" || math.Abs(gotMix-0.6) > 1e-9 {
		t.Fatalf("dep 收到 path=%q mix=%v", gotPath, gotMix)
	}
	s.clearEffectImpulse()
	if s.effAppliedID != 0 {
		t.Fatalf("关闭后应清零，实际 %d", s.effAppliedID)
	}
}
