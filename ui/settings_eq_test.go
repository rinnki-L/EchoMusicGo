package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEQStateNormalized(t *testing.T) {
	s := EQState{Preamp: 100, Gains: [EQBandCount]float64{99, -99, 0, 0, 0, 0, 0, 0, 0, 0}}
	n := s.normalized()
	if n.Preamp != eqMaxPreampDB {
		t.Errorf("前级 = %v, want %v", n.Preamp, eqMaxPreampDB)
	}
	if n.Gains[0] != eqMaxGainDB || n.Gains[1] != eqMinGainDB {
		t.Errorf("增益未收敛: %v %v", n.Gains[0], n.Gains[1])
	}
	if (EQState{}).normalized().Preset != "flat" {
		t.Error("空预设应回落到 flat")
	}
}

func TestEQPresetLookup(t *testing.T) {
	if got := eqPresetLabel("rock"); got != "摇滚" {
		t.Errorf("eqPresetLabel(rock) = %q", got)
	}
	if got := eqPresetLabel("does-not-exist"); got != "自定义" {
		t.Errorf("未知预设应为「自定义」，got %q", got)
	}
	if _, ok := eqPresetByKey("pop"); !ok {
		t.Error("pop 预设应存在")
	}
	if _, ok := eqPresetByKey("nope"); ok {
		t.Error("未知 key 不应命中")
	}
}

// NewShell 读取 EQ 偏好后应立即应用到播放内核。
func TestSettingsEQLoadAndApply(t *testing.T) {
	loaded := EQState{
		Enabled: true,
		Bypass:  false,
		Preamp:  2,
		Gains:   [EQBandCount]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
		Preset:  "pop",
	}
	var applied EQState
	s := newTestShell(ShellDeps{
		LoadEQ:  func() (EQState, error) { return loaded, nil },
		ApplyEQ: func(eq EQState) { applied = eq },
	})
	if s.eq != loaded {
		t.Fatalf("s.eq = %+v, want %+v", s.eq, loaded)
	}
	if applied != loaded {
		t.Fatalf("ApplyEQ 收到 %+v, want %+v", applied, loaded)
	}
}

// 读取失败按默认（平直、关闭）显示，并仍把默认值应用到内核。
func TestSettingsEQLoadErrorDefaults(t *testing.T) {
	var applied EQState
	s := newTestShell(ShellDeps{
		LoadEQ:  func() (EQState, error) { return EQState{}, errors.New("磁盘只读") },
		ApplyEQ: func(eq EQState) { applied = eq },
	})
	if s.eq.Enabled || s.eq.Preset != "flat" {
		t.Fatalf("读取失败应按默认: %+v", s.eq)
	}
	if applied.Enabled || applied.Preset != "flat" {
		t.Fatalf("默认值仍应应用: %+v", applied)
	}
}

// 选择预设：更新增益与预设名，并实时应用 + 落盘。
func TestChooseEQPresetAppliesAndSaves(t *testing.T) {
	var applied, saved EQState
	s := newTestShell(ShellDeps{
		ApplyEQ: func(eq EQState) { applied = eq },
		SaveEQ:  func(eq EQState) error { saved = eq; return nil },
	})
	rock, ok := eqPresetByKey("rock")
	if !ok {
		t.Fatal("rock 预设不存在")
	}
	s.chooseEQPreset("rock")
	if s.eq.Preset != "rock" || s.eq.Gains != rock.gains {
		t.Fatalf("选择预设后状态不对: %+v", s.eq)
	}
	if applied.Preset != "rock" || saved.Preset != "rock" || saved.Gains != rock.gains {
		t.Fatalf("预设未应用/落盘: applied=%+v saved=%+v", applied, saved)
	}
}

// 未知预设不改变状态、不落盘。
func TestChooseEQPresetUnknownIgnored(t *testing.T) {
	calls := 0
	s := newTestShell(ShellDeps{SaveEQ: func(EQState) error { calls++; return nil }})
	s.chooseEQPreset("bogus")
	if calls != 0 {
		t.Fatalf("未知预设不应保存，调用 %d 次", calls)
	}
}

func TestSaveEQNilDepsNotice(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.saveEQ()
	if !strings.Contains(s.notice, "只在本次运行生效") {
		t.Fatalf("未接线提示不合格: %q", s.notice)
	}
}

func TestSaveEQError(t *testing.T) {
	s := newTestShell(ShellDeps{SaveEQ: func(EQState) error { return errors.New("磁盘只读") }})
	s.saveEQ()
	if !strings.Contains(s.notice, "保存均衡器设置失败") {
		t.Fatalf("保存失败提示不合格: %q", s.notice)
	}
}

// 设置页出现均衡器卡片与 10 段标签。
func TestSettingsPageShowsEqualizer(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	for _, want := range []string{"均衡器", "启用均衡器", "旁路", "预设", "前级增益", "31 Hz", "16 kHz"} {
		if !tt.HasText(want) {
			t.Errorf("设置页缺少 %q", want)
		}
	}
}

// 均衡器滑杆：拖动期间实时应用（ApplyEQ），松手才落盘（SaveEQ）。
func TestEQSliderAppliesLiveSavesOnRelease(t *testing.T) {
	var applies, saves int
	s := newTestShell(ShellDeps{
		ApplyEQ: func(EQState) { applies++ },
		SaveEQ:  func(EQState) error { saves++; return nil },
	})
	s.eq.Enabled = true
	view := func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			s.eqSliderRow(c, 3, &s.eq.Gains[3], "250 Hz", eqMinGainDB, eqMaxGainDB)
		})
	}
	tt := ui.NewTester(view, 500, 100)
	tt.Frame()

	tt.Press(60, 20)
	tt.Frame()
	tt.Move(200, 20)
	tt.Frame()
	tt.Move(260, 20)
	tt.Frame()
	if applies == 0 {
		t.Fatal("拖动期间应实时应用（ApplyEQ 至少一次）")
	}
	if saves != 0 {
		t.Fatalf("拖动期间不应落盘，saves=%d", saves)
	}

	tt.Release(260, 20)
	tt.Frame()
	if saves == 0 {
		t.Fatal("松手后应落盘一次")
	}
	if s.eq.Preset != eqPresetCustom {
		t.Fatalf("手动调段应标为自定义，got %q", s.eq.Preset)
	}
}

// 预设菜单：点开预设下拉并选择「摇滚」后，状态与落盘都更新。
func TestEQPresetMenuSelect(t *testing.T) {
	var saved EQState
	s := newTestShell(ShellDeps{
		ApplyEQ: func(EQState) {},
		SaveEQ:  func(eq EQState) error { saved = eq; return nil },
	})
	s.page = pageSettings
	// 均衡器在设置页末尾：用很高的窗口让它进入可视区。
	tt := ui.NewTester(ShellView(s), 1000, 4000)
	tt.Frame()
	if err := tt.Click("平直"); err != nil {
		t.Fatalf("点开预设下拉失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("摇滚"); err != nil {
		t.Fatalf("选择「摇滚」失败: %v", err)
	}
	tt.Frame()
	if s.eq.Preset != "rock" {
		t.Fatalf("预设未切换: %q", s.eq.Preset)
	}
	if saved.Preset != "rock" {
		t.Fatalf("预设未落盘: %+v", saved)
	}
}
