package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func pluginRowOf(id, name string, enabled bool, perms ...PluginPermission) PluginRow {
	return PluginRow{
		ID: id, Name: name, Version: "1.0.0", Author: "作者",
		Description: "示例", Enabled: enabled, Permissions: perms,
	}
}

func permOf(id, label, risk string, granted bool) PluginPermission {
	return PluginPermission{ID: id, Label: label, Description: label + "说明", Risk: risk, Granted: granted}
}

func TestPluginsPageStates(t *testing.T) {
	// unavailable：未接线。
	unavail := newTestShell(ShellDeps{})
	unavail.navigate(pagePlugins)
	if unavail.pluginState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", unavail.pluginState)
	}
	tt := ui.NewTester(ShellView(unavail), 1000, 680)
	tt.Frame()
	if !tt.HasText("未接入插件服务") {
		t.Fatalf("unavailable 未提示：%q", tt.Texts())
	}

	// loading。
	loading := newTestShell(ShellDeps{})
	loading.page = pagePlugins
	loading.pluginState = stateLoading
	tt = ui.NewTester(ShellView(loading), 1000, 680)
	tt.Frame()
	if !tt.HasText("插件加载中") {
		t.Fatalf("loading 未显示：%q", tt.Texts())
	}

	// empty。
	empty := newTestShell(ShellDeps{Plugin: PluginDeps{
		List: func() ([]PluginRow, error) { return nil, nil },
	}})
	empty.navigate(pagePlugins)
	if empty.pluginState != stateEmpty {
		t.Fatalf("空列表应 empty，实际 %v", empty.pluginState)
	}
	tt = ui.NewTester(ShellView(empty), 1000, 680)
	tt.Frame()
	if !tt.HasText("还没有安装插件") {
		t.Fatalf("空态文案不符：%q", tt.Texts())
	}

	// error。
	errored := newTestShell(ShellDeps{Plugin: PluginDeps{
		List: func() ([]PluginRow, error) { return nil, errors.New("读取失败") },
	}})
	errored.navigate(pagePlugins)
	if errored.pluginState != stateError {
		t.Fatalf("应 error，实际 %v", errored.pluginState)
	}
	tt = ui.NewTester(ShellView(errored), 1000, 680)
	tt.Frame()
	if !tt.HasText("插件列表加载失败") || !tt.HasText("读取失败") {
		t.Fatalf("error 文案不符：%q", tt.Texts())
	}

	// loaded。
	loaded := newTestShell(ShellDeps{Plugin: PluginDeps{
		List: func() ([]PluginRow, error) {
			return []PluginRow{pluginRowOf("a.b", "示例插件", false,
				permOf("read:library", "读取资料库", "低风险", false))}, nil
		},
	}})
	loaded.navigate(pagePlugins)
	tt = ui.NewTester(ShellView(loaded), 1000, 680)
	tt.Frame()
	if !tt.HasText("示例插件") || !tt.HasText("插件") {
		t.Fatalf("loaded 未渲染插件：%q", tt.Texts())
	}
}

func TestPluginToggleRequiresAuth(t *testing.T) {
	var gotEnable *bool
	s := newTestShell(ShellDeps{Plugin: PluginDeps{
		List: func() ([]PluginRow, error) {
			return []PluginRow{pluginRowOf("a.b", "示例插件", false,
				permOf("read:library", "读取资料库", "低风险", false))}, nil
		},
		SetEnabled: func(id string, enabled bool) error {
			gotEnable = &enabled
			return &authReqErr{missing: []string{"read:library"}}
		},
	}})
	s.reloadPlugins()
	row := &s.pluginRows[0]
	s.togglePluginEnabled(row, true)
	if gotEnable == nil || !*gotEnable {
		t.Fatal("应向 SetEnabled 传 true")
	}
	if !strings.Contains(s.notice, "启用插件失败") {
		t.Fatalf("应提示启用失败：%q", s.notice)
	}
	if s.pluginExpanded != "a.b" {
		t.Fatalf("失败后应展开授权区，实际 %q", s.pluginExpanded)
	}
}

func TestPluginGrantAll(t *testing.T) {
	var gotGranted []string
	var listCalls int
	s := newTestShell(ShellDeps{Plugin: PluginDeps{
		List: func() ([]PluginRow, error) {
			listCalls++
			return []PluginRow{pluginRowOf("a.b", "示例插件", false,
				permOf("read:library", "读取资料库", "低风险", false),
				permOf("process.execute", "运行程序", "高风险", false))}, nil
		},
		SetPermissions: func(id string, granted []string) error {
			gotGranted = granted
			return nil
		},
	}})
	s.reloadPlugins()
	before := listCalls
	s.grantAllPluginPermissions(&s.pluginRows[0])
	if len(gotGranted) != 2 {
		t.Fatalf("应授权两项权限，实际 %v", gotGranted)
	}
	if listCalls <= before {
		t.Fatal("授权后应重新加载列表")
	}
}

func TestPluginPermissionToggleBuildsList(t *testing.T) {
	var gotGranted []string
	s := newTestShell(ShellDeps{Plugin: PluginDeps{
		List: func() ([]PluginRow, error) {
			return []PluginRow{pluginRowOf("a.b", "示例插件", false,
				permOf("read:library", "读取资料库", "低风险", true),
				permOf("network", "网络访问", "中风险", false))}, nil
		},
		SetPermissions: func(id string, granted []string) error {
			gotGranted = granted
			return nil
		},
	}})
	s.reloadPlugins()
	row := &s.pluginRows[0]
	// 模拟开关把第二项翻为已授权。
	row.Permissions[1].Granted = true
	s.togglePluginPermission(row, 1)
	if len(gotGranted) != 2 {
		t.Fatalf("应构造两项授权，实际 %v", gotGranted)
	}
}

func TestPluginInstallFlow(t *testing.T) {
	up := newUpdates()
	installed := false
	s := newTestShell(ShellDeps{
		Update: up.send,
		Plugin: PluginDeps{
			List: func() ([]PluginRow, error) {
				if installed {
					return []PluginRow{pluginRowOf("a.b", "新插件", false)}, nil
				}
				return nil, nil
			},
			PickDir: func() (string, error) { return "/tmp/plug", nil },
			Install: func(srcDir string) (*PluginRow, error) {
				installed = true
				row := pluginRowOf("a.b", "新插件", false)
				return &row, nil
			},
		},
	})
	s.navigate(pagePlugins)
	s.startPluginInstall()
	if !s.pluginBusy {
		t.Fatal("安装应进入 busy")
	}
	up.flush(t, 2) // pick + install 的 update
	if s.pluginBusy {
		t.Fatal("安装完成后应清除 busy")
	}
	if len(s.pluginRows) != 1 || s.pluginRows[0].Name != "新插件" {
		t.Fatalf("安装后列表未刷新：%+v", s.pluginRows)
	}
	if !strings.Contains(s.notice, "已安装插件") {
		t.Fatalf("应提示已安装：%q", s.notice)
	}
}

func TestPluginDependencyErrorKeepsFullReason(t *testing.T) {
	long := "plugin: 插件 a.b 依赖校验失败：缺少依赖插件 com.example.dep（>=1.0.0）；" +
		"依赖 com.example.lib 要求 >=2.0.0，已安装 1.9.9"
	s := newTestShell(ShellDeps{Plugin: PluginDeps{
		List: func() ([]PluginRow, error) {
			return []PluginRow{pluginRowOf("a.b", "示例插件", false)}, nil
		},
		SetEnabled: func(id string, enabled bool) error { return errors.New(long) },
	}})
	s.reloadPlugins()
	s.togglePluginEnabled(&s.pluginRows[0], true)
	if !strings.Contains(s.notice, "已安装 1.9.9") {
		t.Fatalf("依赖错误应保留完整原因（不能按 80 字节截断）：%q", s.notice)
	}
}

func TestPluginReasonTruncatesByRune(t *testing.T) {
	got := pluginReason(errors.New(strings.Repeat("中", 300)))
	runes := []rune(got)
	if len(runes) != 241 || runes[240] != '…' {
		t.Fatalf("应按 rune 截断到 240+省略号，实际 %d", len(runes))
	}
}

// authReqErr 模拟 manager 的授权缺失错误（UI 只需 Error()）。
type authReqErr struct{ missing []string }

func (e *authReqErr) Error() string { return "plugin: 尚有未授权权限" }

func TestPluginPlaybarWidgetsGate(t *testing.T) {
	// 无小组件时播放栏不渲染插件按钮（默认界面不变）。
	plain := newTestShell(ShellDeps{})
	tt := ui.NewTester(ShellView(plain), 1100, 720)
	tt.Frame()
	if tt.HasText("插件：") {
		t.Fatal("无插件时不应渲染插件小组件")
	}
	// 有小组件时渲染（读 s.pluginWidgets，由 deps 注入后 ensurePluginContribs 加载）。
	s := newTestShell(ShellDeps{Plugin: PluginDeps{
		PlaybarWidgets: func() []PluginPlaybarWidget {
			return []PluginPlaybarWidget{{PluginID: "a.b", PluginName: "示例", ID: "w", Label: "示例组件", Action: "open_plugins"}}
		},
	}})
	s.ensurePluginContribs()
	tt = ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("示例组件") {
		t.Fatalf("应渲染插件小组件：%q", tt.Texts())
	}
}
