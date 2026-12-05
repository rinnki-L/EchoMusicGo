package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNormalizeQuality(t *testing.T) {
	cases := []struct{ in, want string }{
		{"standard", "standard"},
		{"higher", "higher"},
		{"flac", "flac"},
		{"FLAC", "flac"},
		{"  Higher ", "higher"},
		{"", "standard"},
		{"320", "standard"},
		{"ultra", "standard"},
	}
	for _, c := range cases {
		if got := normalizeQuality(c.in); got != c.want {
			t.Errorf("normalizeQuality(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSettingsQualityEchoAndFallback(t *testing.T) {
	s := newTestShell(ShellDeps{
		Quality: func() (string, error) { return "flac", nil },
	})
	if s.quality != "flac" || s.qualityPick != 2 {
		t.Fatalf("音质回显：quality=%q pick=%d", s.quality, s.qualityPick)
	}

	bad := newTestShell(ShellDeps{
		Quality: func() (string, error) { return "ultra", nil },
	})
	if bad.quality != "standard" || bad.qualityPick != 0 {
		t.Fatalf("非法音质应回退 standard：quality=%q pick=%d", bad.quality, bad.qualityPick)
	}

	failed := newTestShell(ShellDeps{
		Quality: func() (string, error) { return "", errors.New("读取失败") },
	})
	if failed.quality != "standard" {
		t.Fatalf("读取失败应回退 standard：%q", failed.quality)
	}
}

func TestSettingsChooseQualitySaves(t *testing.T) {
	var saved []string
	s := newTestShell(ShellDeps{
		SetQuality: func(q string) error {
			saved = append(saved, q)
			return nil
		},
	})

	s.chooseQuality("higher")
	if len(saved) != 1 || saved[0] != "higher" {
		t.Fatalf("SetQuality 参数 = %v, want [higher]", saved)
	}
	if s.quality != "higher" || s.qualityPick != 1 {
		t.Fatalf("选择后状态：quality=%q pick=%d", s.quality, s.qualityPick)
	}
	if !strings.Contains(s.notice, "高品") || !strings.Contains(s.notice, "下一次取址") {
		t.Fatalf("缺少保存提示：%q", s.notice)
	}

	// 非法值收敛成 standard 后再保存。
	s.chooseQuality("bogus")
	if len(saved) != 2 || saved[1] != "standard" {
		t.Fatalf("非法值应保存 standard：%v", saved)
	}
}

func TestSettingsChooseQualitySaveError(t *testing.T) {
	s := newTestShell(ShellDeps{
		SetQuality: func(string) error { return errors.New("磁盘只读") },
	})
	s.chooseQuality("flac")
	if s.quality != "flac" {
		t.Fatalf("保存失败仍应保留本次选择：%q", s.quality)
	}
	if !strings.Contains(s.notice, "保存默认音质失败") {
		t.Fatalf("失败提示不合格：%q", s.notice)
	}
}

func TestSettingsVolumeSaves(t *testing.T) {
	saved := make(chan float64, 1)
	s := newTestShell(ShellDeps{
		SaveVolume: func(v float64) error {
			saved <- v
			return nil
		},
	})
	s.volume = 0.42
	s.volumeDirty = true
	s.saveVolume()
	if s.volumeDirty {
		t.Fatal("保存后 volumeDirty 应归零")
	}
	select {
	case v := <-saved:
		if v != 0.42 {
			t.Fatalf("保存音量 = %v, want 0.42", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SaveVolume 未被调用")
	}
}

func TestSettingsPageRender(t *testing.T) {
	saved := make(chan string, 1)
	s := newTestShell(ShellDeps{
		Quality:    func() (string, error) { return "standard", nil },
		SetQuality: func(q string) error { saved <- q; return nil },
		StorageInfo: func() (string, string) {
			return "/tmp/echo-store", "/tmp/echo-store/library.db"
		},
		About: func() string { return "echo-music-go test-build" },
		Login: LoginDeps{
			CurrentUser: func() (string, bool) { return "阿林", true },
		},
	})
	s.page = pageSettings

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	for _, want := range []string{
		"设置", "默认音质", "标准", "当前：标准",
		"音量", "存储目录", "/tmp/echo-store", "资料库文件",
		"/tmp/echo-store/library.db", "当前账号", "阿林",
		"版本", "echo-music-go test-build",
	} {
		if !tt.HasText(want) {
			t.Errorf("设置页缺少 %q", want)
		}
	}
	// Cloudy 设置分类：外观（跟随系统/亮/暗 + 强调色）已真正接线。
	for _, want := range []string{"外观", "主题", "跟随系统", "强调色"} {
		if !tt.HasText(want) {
			t.Errorf("设置页缺少外观分类 %q", want)
		}
	}

	if err := tt.Click("标准"); err != nil {
		t.Fatalf("点击音质下拉失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("高品"); err != nil {
		t.Fatalf("选择「高品」失败: %v", err)
	}
	tt.Frame()
	select {
	case got := <-saved:
		if got != "higher" {
			t.Fatalf("点击后 SetQuality 参数 = %q, want higher", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("点击「高品」后未调用 SetQuality")
	}
	if !strings.Contains(s.notice, "高品") {
		t.Fatalf("点击后缺少提示：%q", s.notice)
	}
}

func TestSettingsShowsNotWired(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("存储目录") || !tt.HasText("未接入") {
		t.Fatal("nil 依赖的存储/账号信息应显示「未接入」")
	}
	if tt.HasText("迷你播放器") || tt.HasText("桌面歌词") {
		t.Fatal("窗口动作未接线时不应出现入口")
	}
}

func TestSettingsWindowEntries(t *testing.T) {
	minis, lyrics := 0, 0
	s := newTestShell(ShellDeps{
		ToggleMini:          func() { minis++ },
		ToggleDesktopLyrics: func() { lyrics++ },
	})
	s.page = pageSettings
	// 阶段二加了 46px 标题栏、播放栏 72→88：640 高时窗口类设置已在滚动区
	// 折叠线以下，测试用更高的窗口点击，不改变「设置页可滚动」的实际行为。
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()

	if err := tt.Click("迷你播放器"); err != nil {
		t.Fatalf("点击「迷你播放器」失败: %v", err)
	}
	if err := tt.Click("桌面歌词"); err != nil {
		t.Fatalf("点击「桌面歌词」失败: %v", err)
	}
	if minis != 1 || lyrics != 1 {
		t.Fatalf("窗口动作调用次数：mini=%d lyrics=%d", minis, lyrics)
	}
}

// 关闭到托盘开关：默认开启、能读到持久化的 false、点击即保存。
func TestSettingsCloseToTrayToggle(t *testing.T) {
	saved := make(chan bool, 2)
	s := newTestShell(ShellDeps{
		LoadCloseToTray: func() (bool, error) { return true, nil },
		SaveCloseToTray: func(on bool) error { saved <- on; return nil },
	})
	if !s.closeToTray {
		t.Fatal("读取到开启时状态应为 true")
	}
	s.page = pageSettings
	// 同上：窗口类设置需要滚动到，测试取更高的窗口。
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("关闭主窗口时最小化到托盘") {
		t.Fatal("设置页缺少关闭到托盘开关")
	}

	if err := tt.Click("关闭主窗口时最小化到托盘"); err != nil {
		t.Fatalf("点击开关失败: %v", err)
	}
	tt.Frame()
	select {
	case got := <-saved:
		if got {
			t.Fatalf("点击后应保存 false，实际 %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("点击开关后未调用 SaveCloseToTray")
	}
	if s.closeToTray {
		t.Fatal("点击后本地状态应为 false")
	}
	if !strings.Contains(s.notice, "退出应用") {
		t.Fatalf("关闭开关的提示不合格: %q", s.notice)
	}
}

func TestSettingsCloseToTrayReadsPersistedFalse(t *testing.T) {
	s := newTestShell(ShellDeps{
		LoadCloseToTray: func() (bool, error) { return false, nil },
	})
	if s.closeToTray {
		t.Fatal("持久化为 false 时开关应关闭")
	}
}

// 读取失败按缺省（开启）显示，与 main.go 的关闭行为保持一致，
// 不能出现「界面显示关、实际却留在托盘」。
func TestSettingsCloseToTrayLoadErrorDefaultsOn(t *testing.T) {
	s := newTestShell(ShellDeps{
		LoadCloseToTray: func() (bool, error) { return false, errors.New("磁盘只读") },
	})
	if !s.closeToTray {
		t.Fatal("读取失败应显示为开启（缺省值）")
	}
}

func TestSettingsCloseToTraySaveError(t *testing.T) {
	s := newTestShell(ShellDeps{
		SaveCloseToTray: func(bool) error { return errors.New("磁盘只读") },
	})
	s.setCloseToTray(true)
	if !strings.Contains(s.notice, "失败") {
		t.Fatalf("保存失败应有提示: %q", s.notice)
	}
}

// 未接线时设置页不出现假入口，但也不 panic。
func TestSettingsCloseToTrayNotWired(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if tt.HasText("关闭主窗口时最小化到托盘") {
		t.Fatal("未接线时不应出现关闭到托盘开关")
	}
}

func TestSidebarOpensSettings(t *testing.T) {
	s := newTestShell(ShellDeps{})
	// 设置入口已移出侧栏，经 Ctrl+K 命令面板仍可到达；窗口拉高到 900。
	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	s.openCommandPalette()
	s.cmdQuery = "设置"
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("命令面板「设置」失败: %v", err)
	}
	tt.Frame()
	if s.page != pageSettings || !tt.HasText("默认音质") {
		t.Fatalf("设置页未打开：page=%v", s.page)
	}
}

// 设置页「存储目录 / 资料库文件」可复制到剪贴板（P2）。
func TestSettingsCopyStoragePath(t *testing.T) {
	var copied []string
	s := newTestShell(ShellDeps{
		StorageInfo: func() (string, string) { return "/data/echo", "/data/echo/library.db" },
		CopyText:    func(text string) error { copied = append(copied, text); return nil },
	})
	s.page = pageSettings

	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if err := tt.Click("复制存储目录"); err != nil {
		t.Fatalf("点击复制存储目录失败: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "/data/echo" {
		t.Fatalf("复制内容不符: %v", copied)
	}
	if !strings.Contains(s.notice, "已复制存储目录") {
		t.Fatalf("notice=%q", s.notice)
	}
}
