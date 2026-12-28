package ui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const barrageTestHash = "0123456789abcdef0123456789abcdef"

func TestBarragePrefsDefaultOffAndClamp(t *testing.T) {
	s := newTestShell(ShellDeps{})
	if s.barrageEnabled || s.barrageMVEnabled {
		t.Fatalf("弹幕必须默认关闭：song=%v mv=%v", s.barrageEnabled, s.barrageMVEnabled)
	}
	if s.barrageOpacity != 100 || s.barrageSpeed != 1 || s.barrageFontSize != 16 ||
		s.barrageDensity != 2 || s.barrageArea != 50 {
		t.Fatalf("默认外观不符：%+v", s.currentBarragePrefs())
	}
	p := normalizeBarragePrefs(BarragePrefs{Opacity: 1, Speed: 9, FontSize: 99, Density: 0, Area: 33})
	if p.Opacity != 20 || p.Speed != 1 || p.FontSize != 16 || p.Density != 2 || p.Area != 50 {
		t.Fatalf("越界未收敛：%+v", p)
	}
}

func TestBarrageIntervalAndTravel(t *testing.T) {
	if barrageInterval(1) != 4500*time.Millisecond ||
		barrageInterval(2) != 2800*time.Millisecond ||
		barrageInterval(3) != 1400*time.Millisecond {
		t.Fatalf("密度间隔不符：%v/%v/%v", barrageInterval(1), barrageInterval(2), barrageInterval(3))
	}
	// 100px/s × 1× 跑 100+50 px = 1.5s。
	if got := barrageTravel(100, 50, 1); got != 1500*time.Millisecond {
		t.Fatalf("travel=%v", got)
	}
	if got := barrageTravel(100, 50, 2); got != 750*time.Millisecond {
		t.Fatalf("2x travel=%v", got)
	}
}

func TestBarragePanelOpensAndPersists(t *testing.T) {
	var saved []BarragePrefs
	s, _ := npTestShell(t, ShellDeps{
		SaveBarrage: func(p BarragePrefs) error {
			saved = append(saved, p)
			return nil
		},
	})
	tt := openNP(t, s)
	if err := tt.Click("弹幕"); err != nil {
		t.Fatalf("打开弹幕面板失败：%v", err)
	}
	tt.Frame()
	if !s.barragePanel || s.barragePanelMode != barrageModeSong {
		t.Fatalf("面板未打开：open=%v mode=%d", s.barragePanel, s.barragePanelMode)
	}
	if !tt.HasText("显示弹幕") || !tt.HasText("发送") || !tt.HasText("透明度") {
		t.Fatalf("面板内容缺失：%q", tt.Texts())
	}
	if err := tt.Click("显示弹幕"); err != nil {
		t.Fatalf("点击显示弹幕失败：%v", err)
	}
	tt.Frame()
	if !s.barrageEnabled {
		t.Fatal("开关未打开")
	}
	if len(saved) == 0 || !saved[len(saved)-1].SongEnabled || saved[len(saved)-1].MVEnabled {
		t.Fatalf("未保存开关：%+v", saved)
	}
}

func TestBarrageLoadsAndSpawns(t *testing.T) {
	calls := 0
	s, _ := npTestShell(t, ShellDeps{
		BarrageSong: func(_ context.Context, hash string) (*BarrageData, error) {
			calls++
			if hash != barrageTestHash {
				t.Fatalf("hash=%q", hash)
			}
			return &BarrageData{ResourceID: "154262", Comments: []BarrageItem{
				{Content: "第一条弹幕"}, {Content: "第二条弹幕"},
			}}, nil
		},
	})
	s.nowPlaying.Hash = barrageTestHash
	s.barrageEnabled = true
	tt := openNP(t, s)
	for i := 0; i < 120 && len(s.barrageFlights) == 0; i++ {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	if calls != 1 {
		t.Fatalf("读取次数=%d，期望 1", calls)
	}
	if s.barrageState != stateLoaded {
		t.Fatalf("state=%v err=%q", s.barrageState, s.barrageErr)
	}
	if len(s.barrageFlights) == 0 {
		t.Fatalf("没有弹幕起飞：pool=%d state=%v", len(s.barragePool), s.barrageState)
	}
	if s.barrageFlights[0].Text == "" {
		t.Fatalf("flight=%+v", s.barrageFlights[0])
	}
}

func TestBarrageDisableClearsAndStopsLoading(t *testing.T) {
	calls := 0
	s, _ := npTestShell(t, ShellDeps{
		BarrageSong: func(context.Context, string) (*BarrageData, error) {
			calls++
			return &BarrageData{Comments: []BarrageItem{{Content: "x"}}}, nil
		},
	})
	s.nowPlaying.Hash = barrageTestHash
	s.barrageEnabled = true
	s.barrageEnsureLoaded(barrageModeSong, barrageTestHash)
	for i := 0; i < 20; i++ {
		s.updateGate.frame()
		time.Sleep(time.Millisecond)
	}
	s.barrageFlights = []barrageFlight{{Text: "x"}}
	s.setBarrageEnabled(barrageModeSong, false)
	if s.barrageEnabled {
		t.Fatal("关闭失败")
	}
	if len(s.barrageFlights) != 0 || len(s.barragePool) != 0 || s.barrageScope != "" {
		t.Fatalf("关闭未清空：flights=%d pool=%d scope=%q", len(s.barrageFlights), len(s.barragePool), s.barrageScope)
	}
	before := calls
	s.barrageEnsureLoaded(barrageModeSong, barrageTestHash)
	if calls != before {
		t.Fatal("关闭后不应再加载")
	}
}

func TestBarrageErrorDoesNotRetryEveryFrame(t *testing.T) {
	var calls atomic.Int32
	s, _ := npTestShell(t, ShellDeps{
		BarrageSong: func(context.Context, string) (*BarrageData, error) {
			calls.Add(1)
			return nil, errors.New("boom")
		},
	})
	s.nowPlaying.Hash = barrageTestHash
	s.barrageEnabled = true
	tt := openNP(t, s)
	for i := 0; i < 40; i++ {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("失败后连续渲染不应重复请求，calls=%d", got)
	}
	if s.barrageState != stateError {
		t.Fatalf("应为 error 态，实际 %v", s.barrageState)
	}
	// 用户显式重试才允许再请求一次。
	s.barrageRetry(barrageModeSong)
	for i := 0; i < 20; i++ {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("显式重试应再请求一次，calls=%d", got)
	}
}

func TestBarrageRecentTextDedup(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.barragePool = []BarrageItem{
		{Content: "重复弹幕", UserID: "u1"},
		{Content: "重复弹幕", UserID: "u1"},
		{Content: "重复弹幕", UserID: "u2"},
		{Content: "另一条", UserID: "u1"},
	}
	now := time.Now()
	if text, _, ok := s.barrageNextText(now); !ok || text != "重复弹幕" {
		t.Fatalf("首条不符: %q ok=%v", text, ok)
	}
	// 同文本不同 user_id 是不同弹幕，应保留。
	if text, _, ok := s.barrageNextText(now.Add(time.Second)); !ok || text != "重复弹幕" {
		t.Fatalf("不同 user_id 不应被去重: %q ok=%v", text, ok)
	}
	if text, _, ok := s.barrageNextText(now.Add(2 * time.Second)); !ok || text != "另一条" {
		t.Fatalf("第三条文本应上屏: %q ok=%v", text, ok)
	}
	if text, _, ok := s.barrageNextText(now.Add(3 * time.Second)); ok {
		t.Fatalf("全池均在同一 user_id+text 去重窗口内时应无新弹幕: %q", text)
	}
	// 20 秒窗口过期后允许同一 user_id+text 再次出现。
	if text, _, ok := s.barrageNextText(now.Add(barrageDedupWindow + time.Second)); !ok || text != "重复弹幕" {
		t.Fatalf("窗口过期后应重新上屏: %q ok=%v", text, ok)
	}
}

func TestBarrageOwnPendingUsesUserIDForDedup(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.barragePendingOwn = []BarrageItem{{Content: "自己发的", UserID: "42", Mine: true}}
	now := time.Now()
	if text, own, ok := s.barrageNextText(now); !ok || text != "自己发的" || !own {
		t.Fatalf("本人待飞应上屏: %q own=%v ok=%v", text, own, ok)
	}
	s.barragePool = []BarrageItem{
		{Content: "自己发的", UserID: "42"},
		{Content: "自己发的", UserID: "43"},
	}
	s.barrageCursor = 0
	text, own, ok := s.barrageNextText(now.Add(time.Second))
	if !ok || text != "自己发的" || own {
		t.Fatalf("同文本不同 user_id 应可上屏: %q own=%v ok=%v", text, own, ok)
	}
}

func TestBarrageClosePagesClearFlights(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.npOpen = true
	s.barrageFlights = []barrageFlight{{Text: "飞行中"}}
	s.barragePendingOwn = []BarrageItem{{Content: "待飞", UserID: "42", Mine: true}}
	s.closeNowPlaying()
	if len(s.barrageFlights) != 0 || len(s.barragePendingOwn) != 0 {
		t.Fatalf("关闭播放页应清空飞行弹幕: flights=%d pending=%d", len(s.barrageFlights), len(s.barragePendingOwn))
	}

	s.page = pageMV
	s.barrageFlights = []barrageFlight{{Text: "MV 飞行中"}}
	s.switchPage(pageHome)
	if len(s.barrageFlights) != 0 {
		t.Fatalf("离开 MV 页应清空飞行弹幕: %d", len(s.barrageFlights))
	}
	if s.barragePanel {
		t.Fatal("离开 MV 页应关闭弹幕面板")
	}
}

func TestBarrageSendSuccessAndFailure(t *testing.T) {
	var gotHash, gotName, gotContent string
	s, _ := npTestShell(t, ShellDeps{
		SendBarrageSong: func(_ context.Context, hash, name, content string) error {
			gotHash, gotName, gotContent = hash, name, content
			return nil
		},
	})
	s.nowPlaying.Hash = barrageTestHash
	s.loggedIn = true
	s.barrageDraft = "  测试弹幕  "
	s.barrageSend(barrageModeSong)
	for i := 0; i < 20; i++ {
		s.updateGate.frame()
		time.Sleep(time.Millisecond)
	}
	if gotHash != barrageTestHash || gotContent != "测试弹幕" || gotName != "晴天" {
		t.Fatalf("发送参数 hash=%q name=%q content=%q", gotHash, gotName, gotContent)
	}
	if s.barrageDraft != "" {
		t.Fatalf("成功后草稿未清空：%q", s.barrageDraft)
	}
	if !strings.Contains(s.notice, "平台审核") || s.barragePanel {
		t.Fatalf("成功提示/关面板不符：notice=%q panel=%v", s.notice, s.barragePanel)
	}

	s2, _ := npTestShell(t, ShellDeps{
		SendBarrageSong: func(context.Context, string, string, string) error {
			return errors.New("boom")
		},
	})
	s2.nowPlaying.Hash = barrageTestHash
	s2.loggedIn = true
	s2.barrageDraft = "失败弹幕"
	s2.barrageSend(barrageModeSong)
	for i := 0; i < 20; i++ {
		s2.updateGate.frame()
		time.Sleep(time.Millisecond)
	}
	if !s2.barrageStatusErr || !strings.Contains(s2.barrageStatus, "发送失败") {
		t.Fatalf("失败状态=%q err=%v", s2.barrageStatus, s2.barrageStatusErr)
	}
	if s2.barrageDraft != "失败弹幕" {
		t.Fatalf("失败不应清草稿：%q", s2.barrageDraft)
	}
}

func TestBarrageSendValidation(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.nowPlaying.Hash = barrageTestHash
	s.barrageSend(barrageModeSong) // 未登录
	if !s.barrageStatusErr || !strings.Contains(s.barrageStatus, "登录") {
		t.Fatalf("未登录状态=%q", s.barrageStatus)
	}
	s.loggedIn = true
	s.barrageDraft = strings.Repeat("字", 101)
	s.barrageSend(barrageModeSong)
	if !strings.Contains(s.barrageStatus, "100 字") {
		t.Fatalf("超长状态=%q", s.barrageStatus)
	}
}

func TestBarrageMVPanelUsesMVEnabled(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageMV
	s.mvHash = barrageTestHash
	s.mvTitle = "MV 标题"
	s.toggleBarragePanel(barrageModeMV)
	tt := ui.NewTester(ShellView(s), 900, 700)
	tt.Frame()
	if !s.barragePanel || s.barragePanelMode != barrageModeMV {
		t.Fatalf("MV 面板未打开：%v/%d", s.barragePanel, s.barragePanelMode)
	}
}
