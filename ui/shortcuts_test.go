package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestShortcutActionFor(t *testing.T) {
	cases := []struct {
		mods ui.Modifiers
		key  ui.Key
		want shortcutAction
	}{
		{0, ui.KeySpace, shortcutTogglePlay},
		{0, ui.KeyLeft, shortcutSeekBack},
		{0, ui.KeyRight, shortcutSeekForward},
		{ui.Ctrl, ui.KeyLeft, shortcutPrev},
		{ui.Ctrl, ui.KeyRight, shortcutNext},
		{ui.Ctrl, ui.KeyL, shortcutToggleLyrics},
		{ui.Ctrl, ui.KeyP, shortcutToggleNowPlaying},
		{ui.Ctrl, ui.KeyUp, shortcutVolumeUp},
		{ui.Ctrl, ui.KeyDown, shortcutVolumeDown},
		{ui.Ctrl, ui.Key1, shortcutToggleMini},
		{ui.Ctrl, ui.Key2, shortcutToggleDesktopLyrics},
		{ui.Ctrl, ui.KeyComma, shortcutOpenSettings},
		{ui.Ctrl, ui.KeyQ, shortcutQuit},

		// 未定义组合不占用，留给输入法/系统。
		{ui.Ctrl, ui.KeySpace, shortcutNone},
		{ui.Shift, ui.KeySpace, shortcutNone},
		{ui.Shift | ui.Ctrl, ui.KeyL, shortcutNone},
		{ui.Alt, ui.KeyLeft, shortcutNone},
		{0, ui.KeyL, shortcutNone},
	}
	for _, c := range cases {
		if got := shortcutActionFor(c.mods, c.key); got != c.want {
			t.Errorf("shortcutActionFor(%v, %v) = %v, want %v", c.mods, c.key, got, c.want)
		}
	}
}

func TestSeekByClampsToRange(t *testing.T) {
	fp := &fakePlayer{dur: 60 * time.Second, pos: 58 * time.Second}
	s := newTestShell(ShellDeps{Player: fp})

	s.seekBy(shortcutSeekStep)
	if fp.pos != 60*time.Second {
		t.Fatalf("向前越界应 clamp 到 Duration：%v", fp.pos)
	}

	fp.pos = 2 * time.Second
	s.seekBy(-shortcutSeekStep)
	if fp.pos != 0 {
		t.Fatalf("向后越界应 clamp 到 0：%v", fp.pos)
	}

	fp.dur = 0
	fp.pos = 1 * time.Second
	s.seekBy(-shortcutSeekStep)
	if fp.pos != 0 {
		t.Fatalf("时长未知时仍不应为负：%v", fp.pos)
	}
}

func TestShortcutsFireThroughWindow(t *testing.T) {
	fp := &fakePlayer{}
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	quits := 0
	s := newTestShell(ShellDeps{
		Queue:  q,
		Player: fp,
		Quit:   func() { quits++ },
	})
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	tt.Key(0, ui.KeySpace)
	if !fp.playing {
		t.Fatal("Space 应开始播放")
	}

	fp.dur = 3 * time.Minute
	fp.pos = time.Minute
	tt.Key(0, ui.KeyRight)
	if fp.seeks != 1 || fp.pos != time.Minute+shortcutSeekStep {
		t.Fatalf("Right 应 +5s：seeks=%d pos=%v", fp.seeks, fp.pos)
	}

	tt.Key(ui.Ctrl, ui.KeyRight)
	if q.Index() != 1 {
		t.Fatalf("Ctrl+Right 应下一首：index=%d", q.Index())
	}
	tt.Key(ui.Ctrl, ui.KeyLeft)
	if q.Index() != 0 {
		t.Fatalf("Ctrl+Left 应上一首：index=%d", q.Index())
	}

	tt.Key(ui.Ctrl, ui.KeyL)
	if !s.lyricsOpen {
		t.Fatal("Ctrl+L 应打开歌词面板")
	}
	tt.Key(ui.Ctrl, ui.KeyL)
	if s.lyricsOpen {
		t.Fatal("Ctrl+L 应再按一次关闭")
	}

	tt.Key(ui.Ctrl, ui.KeyComma)
	if s.page != pageSettings {
		t.Fatalf("Ctrl+, 应切到设置：page=%v", s.page)
	}

	tt.Key(ui.Ctrl, ui.KeyQ)
	if quits != 1 {
		t.Fatalf("Ctrl+Q 应调用 Quit 一次：%d", quits)
	}
}

// 输入框聚焦时，单键快捷键必须让路（否则空格/方向键会抢输入）。
func TestShortcutsYieldToTextFocus(t *testing.T) {
	fp := &fakePlayer{}
	s := newTestShell(ShellDeps{Player: fp})
	s.page = pageSearch
	s.query = "晴天"
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	if err := tt.Click("搜索关键词"); err != nil {
		t.Skipf("当前 MyGo 版本无法通过文案聚焦输入框: %v", err)
	}
	tt.Frame()
	if !tt.Focused("搜索关键词") {
		t.Skip("输入框未获得焦点，跳过焦点让路断言")
	}
	tt.Key(0, ui.KeySpace)
	if fp.playing {
		t.Fatal("输入框聚焦时 Space 不应触发播放")
	}
}

// 设置页「快捷键」区：列窗口快捷键 + 全局快捷键，冲突以 ⚠ 标注。
func TestSettingsShortcutSectionShowsConflicts(t *testing.T) {
	s := newTestShell(ShellDeps{
		GlobalShortcuts: func() []ShortcutInfo {
			return []ShortcutInfo{
				{Accelerator: "Ctrl+Shift+Space", Description: "播放 / 暂停"},
				{Accelerator: "Ctrl+Shift+K", Description: "上一首", Conflict: "已被其它程序占用"},
			}
		},
	})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	for _, want := range []string{"快捷键", "Ctrl+Shift+Space", "Ctrl+Shift+K", "已被其它程序占用", "Ctrl+M"} {
		if !tt.HasText(want) {
			t.Fatalf("快捷键区缺少 %q；已渲染：%v", want, tt.Texts())
		}
	}
}

// 迷你播放器：音量行 + 可拖动进度（有百分比与时间文本）。
func TestMiniVolumeAndProgressRender(t *testing.T) {
	fp := &fakePlayer{pos: 30 * time.Second, dur: 120 * time.Second}
	s := newTestShell(ShellDeps{Queue: newLocalQueue(song("1", "一")), Player: fp})
	tt := ui.NewTester(MiniView(s), 380, 168)
	tt.Frame()
	if !tt.HasText("主界面") {
		t.Fatal("迷你窗缺少「主界面」按钮")
	}
	if !tt.HasText("100%") {
		t.Fatalf("迷你窗缺少音量百分比；已渲染：%v", tt.Texts())
	}
	if !tt.HasText("0:30") || !tt.HasText("2:00") {
		t.Fatalf("迷你窗缺少进度时间；已渲染：%v", tt.Texts())
	}
}

func TestStepVolumeClampsAndSaves(t *testing.T) {
	saved := make(chan float64, 2)
	s := newTestShell(ShellDeps{SaveVolume: func(v float64) error { saved <- v; return nil }})
	// 音量上限已提到 150%：1.48 + 0.05 应收敛到 1.5，而不是压回 1。
	s.volume = 1.48
	s.stepVolume(0.05)
	if s.volume != volumeMax {
		t.Fatalf("上越界应收敛到 %v，实际 %v", volumeMax, s.volume)
	}
	s.stepVolume(-5)
	if s.volume != 0 {
		t.Fatalf("下越界应到 0，实际 %v", s.volume)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-saved:
		case <-time.After(2 * time.Second):
			t.Fatal("音量调整未落盘")
		}
	}
}

func TestResetShortcutBindings(t *testing.T) {
	orig := shortcutBindings
	defer func() { shortcutBindings = orig }()
	// 复制一份，避免污染其他测试。
	shortcutBindings = append([]struct {
		mods   ui.Modifiers
		key    ui.Key
		action shortcutAction
		label  string
	}(nil), orig...)
	idx := 0
	setShortcutBinding(idx, shortcutChoices[shortcutBindings[idx].action][1])
	if shortcutBindings[idx].label == shortcutChoices[shortcutBindings[idx].action][0].label {
		t.Fatal("自定义未生效")
	}
	resetShortcutBindings()
	if got, want := shortcutBindings[idx].label, shortcutChoices[shortcutBindings[idx].action][0].label; got != want {
		t.Fatalf("恢复默认后 = %q, want %q", got, want)
	}
}

// 空格/快捷键切换播放后，播放栏按钮文案必须跟着换（不需要再点一下按钮）。
func TestShortcutTogglePlayRepaintsButton(t *testing.T) {
	fp := &fakePlayer{}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("播放") {
		t.Fatalf("初始应显示播放：%v", tt.Texts())
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !fp.playing || !tt.HasText("暂停") {
		t.Fatalf("空格后按钮未变成暂停：playing=%v", fp.playing)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if fp.playing || !tt.HasText("播放") {
		t.Fatalf("再次空格后按钮未变回播放：playing=%v", fp.playing)
	}
}

// 录制窗口键：按下 Ctrl+K 后写进绑定并落盘（编码值，能再次解码）。
func TestRecordLocalShortcut(t *testing.T) {
	// 深拷贝：录制会就地改这个包级切片的元素，只存切片头复原不了。
	orig := append([]struct {
		mods   ui.Modifiers
		key    ui.Key
		action shortcutAction
		label  string
	}(nil), shortcutBindings...)
	t.Cleanup(func() { shortcutBindings = orig })
	var saved map[string]string
	s := newTestShell(ShellDeps{
		SaveShortcutOverrides: func(m map[string]string) error { saved = m; return nil },
	})
	s.startShortcutRecording(shortcutTogglePlay, false)
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	tt.KeyRepeat(ui.Ctrl|ui.Shift, ui.KeyJ)
	tt.Frame()
	tt.KeyUp(ui.KeyJ)
	for _, b := range shortcutBindings {
		if b.action != shortcutTogglePlay {
			continue
		}
		if b.mods != ui.Ctrl|ui.Shift || b.key != ui.KeyJ {
			t.Fatalf("录制结果 = %v/%v", b.mods, b.key)
		}
	}
	if saved["toggle_play"] != encodeBinding(ui.Ctrl|ui.Shift, ui.KeyJ) {
		t.Fatalf("未保存编码绑定：%v", saved)
	}
}

// 录制全局键并立即下发 main；Esc 清空。
func TestRecordGlobalShortcutAndClear(t *testing.T) {
	// 深拷贝：录制会就地改这个包级切片的元素，只存切片头复原不了。
	orig := append([]struct {
		mods   ui.Modifiers
		key    ui.Key
		action shortcutAction
		label  string
	}(nil), shortcutBindings...)
	t.Cleanup(func() { shortcutBindings = orig })
	var applied bool
	var appliedMap map[string]string
	s := newTestShell(ShellDeps{
		SaveGlobalShortcuts:  func(bool, map[string]string) error { return nil },
		ApplyGlobalShortcuts: func(_ bool, m map[string]string) { applied = true; appliedMap = m },
	})
	s.startShortcutRecording(shortcutToggleLyrics, true)
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	tt.KeyRepeat(0, ui.KeyF9)
	tt.Frame()
	tt.KeyUp(ui.KeyF9)
	if !applied || appliedMap["toggle_lyrics"] != "F9" {
		t.Fatalf("全局键未应用：%v enabled=%v current=%v rec=%v/%v notice=%q", appliedMap, applied, s.globalShortcuts, s.shortcutRecording, s.shortcutRecordingGlobal, s.notice)
	}
	s.startShortcutRecording(shortcutToggleLyrics, true)
	tt.Frame()
	tt.KeyDown(ui.KeyEscape)
	tt.Frame()
	tt.KeyUp(ui.KeyEscape)
	if _, ok := appliedMap["toggle_lyrics"]; ok {
		t.Fatalf("Esc 未清空：%v", appliedMap)
	}
}

// 首次关窗询问框：应用内渲染，选择后回调窗口层。
func TestClosePromptChoices(t *testing.T) {
	var got []bool
	s := newTestShell(ShellDeps{CloseChoice: func(min bool) { got = append(got, min) }})
	s.ShowClosePrompt()
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("关闭窗口") || !tt.HasText("最小化到托盘") || !tt.HasText("直接关闭") {
		t.Fatalf("询问框缺少内容：%v", tt.Texts())
	}
	if err := tt.Click("最小化到托盘"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(got) != 1 || !got[0] || s.closePromptOpen {
		t.Fatalf("选择结果 = %v open=%v", got, s.closePromptOpen)
	}

	s.ShowClosePrompt()
	tt.Frame()
	if err := tt.Click("直接关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(got) != 2 || got[1] {
		t.Fatalf("第二次选择 = %v", got)
	}
}

func TestRunShortcutActionByName(t *testing.T) {
	shown := 0
	s := newTestShell(ShellDeps{ShowMain: func() { shown++ }})
	if !s.RunShortcutAction("show_main") || shown != 1 {
		t.Fatalf("show_main 未执行: shown=%d", shown)
	}
	if s.RunShortcutAction("missing") {
		t.Fatal("未知动作不应报告成功")
	}
}

// 新增的全局动作清空后保留空串哨兵，默认值补链不会把它注册回来；
// 其余动作仍按既有语义从映射里移除。
func TestClearLockShortcutKeepsSentinel(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.setGlobalShortcut(shortcutLockDesktopLyrics, "")
	if v, ok := s.globalShortcuts["lock_desktop_lyrics"]; !ok || v != "" {
		t.Fatalf("清空后应保留空串哨兵，实际 ok=%v v=%q", ok, v)
	}
	s.EnsureGlobalShortcutDefault("lock_desktop_lyrics", "Ctrl+Alt+L")
	if v, _ := s.globalShortcuts["lock_desktop_lyrics"]; v != "" {
		t.Fatalf("已清空的锁定键被默认值复活：%q", v)
	}
	s.setGlobalShortcut(shortcutToggleLyrics, "")
	if _, ok := s.globalShortcuts["toggle_lyrics"]; ok {
		t.Fatalf("其余动作清空后应移除键")
	}
}
