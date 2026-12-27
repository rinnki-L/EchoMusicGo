package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func graphManifest(id, version string) Manifest {
	return Manifest{ID: id, Name: id, Version: version}
}

func TestResolveDependenciesTopologicalOrder(t *testing.T) {
	base := graphManifest("base.lib", "1.2.0")
	middle := graphManifest("middle.lib", "1.0.0")
	middle.Dependencies = map[string]string{"base.lib": ">=1.0.0 <2.0.0"}
	app := graphManifest("app.main", "2.0.0")
	app.Dependencies = map[string]string{"middle.lib": ">=1.0.0"}
	res := ResolveDependencies([]Manifest{app, middle, base}, map[string]bool{
		"base.lib": true, "middle.lib": true, "app.main": true,
	})
	if len(res.Errors) != 0 {
		t.Fatalf("不应有错误: %v", res.Errors)
	}
	want := []string{"base.lib", "middle.lib", "app.main"}
	if strings.Join(res.Order, ",") != strings.Join(want, ",") {
		t.Fatalf("拓扑顺序不符: %v，期望 %v", res.Order, want)
	}
}

func TestResolveDependenciesLoadOrder(t *testing.T) {
	a := graphManifest("a.plugin", "1.0.0")
	b := graphManifest("b.plugin", "1.0.0")
	b.LoadAfter = []string{"a.plugin"}
	c := graphManifest("c.plugin", "1.0.0")
	c.LoadBefore = []string{"a.plugin"}
	res := ResolveDependencies([]Manifest{a, b, c}, map[string]bool{
		"a.plugin": true, "b.plugin": true, "c.plugin": true,
	})
	if len(res.Errors) != 0 {
		t.Fatalf("不应有错误: %v", res.Errors)
	}
	if strings.Join(res.Order, ",") != "c.plugin,a.plugin,b.plugin" {
		t.Fatalf("加载顺序不符: %v", res.Order)
	}
}

func TestResolveDependenciesMissingAndDisabled(t *testing.T) {
	app := graphManifest("app.main", "1.0.0")
	app.Dependencies = map[string]string{"missing.dep": ">=1.0.0"}
	res := ResolveDependencies([]Manifest{app}, map[string]bool{"app.main": true})
	if !strings.Contains(res.ErrorFor("app.main"), "缺少依赖插件 missing.dep") {
		t.Fatalf("缺失依赖报错不符: %v", res.Errors)
	}

	app.Dependencies = map[string]string{"dep.lib": ">=1.0.0"}
	dep := graphManifest("dep.lib", "1.0.0")
	res = ResolveDependencies([]Manifest{app, dep}, map[string]bool{"app.main": true})
	if !strings.Contains(res.ErrorFor("app.main"), "需要启用依赖插件 dep.lib") {
		t.Fatalf("停用依赖报错不符: %v", res.Errors)
	}
}

func TestResolveDependenciesVersionMismatch(t *testing.T) {
	app := graphManifest("app.main", "1.0.0")
	app.Dependencies = map[string]string{"dep.lib": ">=2.0.0"}
	dep := graphManifest("dep.lib", "1.9.9")
	res := ResolveDependencies([]Manifest{app, dep}, map[string]bool{
		"app.main": true, "dep.lib": true,
	})
	if !strings.Contains(res.ErrorFor("app.main"), "要求 >=2.0.0，已安装 1.9.9") {
		t.Fatalf("版本不匹配报错不符: %v", res.Errors)
	}
}

func TestResolveDependenciesOptionalMissingAllowed(t *testing.T) {
	app := graphManifest("app.main", "1.0.0")
	app.OptionalDependencies = map[string]string{"extra.ui": ">=1.0.0"}
	res := ResolveDependencies([]Manifest{app}, map[string]bool{"app.main": true})
	if len(res.Errors) != 0 || len(res.Order) != 1 {
		t.Fatalf("可选依赖缺失不应阻断: %+v", res)
	}

	// 已启用的可选依赖仍要满足版本约束。
	extra := graphManifest("extra.ui", "0.9.0")
	res = ResolveDependencies([]Manifest{app, extra}, map[string]bool{
		"app.main": true, "extra.ui": true,
	})
	if !strings.Contains(res.ErrorFor("app.main"), "依赖 extra.ui 要求") {
		t.Fatalf("可选依赖版本不符应报错: %v", res.Errors)
	}
}

func TestResolveDependenciesConflict(t *testing.T) {
	a := graphManifest("a.plugin", "1.0.0")
	b := graphManifest("b.plugin", "1.0.0")
	a.Conflicts = map[string]string{"b.plugin": ">=1.0.0"}
	res := ResolveDependencies([]Manifest{a, b}, map[string]bool{
		"a.plugin": true, "b.plugin": true,
	})
	if !strings.Contains(res.ErrorFor("a.plugin"), "插件冲突") || !strings.Contains(res.ErrorFor("b.plugin"), "插件冲突") {
		t.Fatalf("冲突应双方报错: %v", res.Errors)
	}
	// 冲突插件未启用时不生效。
	res = ResolveDependencies([]Manifest{a, b}, map[string]bool{"a.plugin": true})
	if len(res.Errors) != 0 {
		t.Fatalf("未启用冲突插件不应报错: %v", res.Errors)
	}
}

func TestResolveDependenciesCycle(t *testing.T) {
	a := graphManifest("a.plugin", "1.0.0")
	a.Dependencies = map[string]string{"b.plugin": ">=1.0.0"}
	b := graphManifest("b.plugin", "1.0.0")
	b.Dependencies = map[string]string{"a.plugin": ">=1.0.0"}
	res := ResolveDependencies([]Manifest{a, b}, map[string]bool{
		"a.plugin": true, "b.plugin": true,
	})
	if !strings.Contains(res.ErrorFor("a.plugin"), "循环") || !strings.Contains(res.ErrorFor("b.plugin"), "循环") {
		t.Fatalf("循环应双方报错: %v", res.Errors)
	}
}

func TestResolveDependenciesPropagatesDependencyError(t *testing.T) {
	app := graphManifest("app.main", "1.0.0")
	app.Dependencies = map[string]string{"middle.lib": ">=1.0.0"}
	middle := graphManifest("middle.lib", "1.0.0")
	middle.Dependencies = map[string]string{"base.lib": ">=1.0.0"}
	res := ResolveDependencies([]Manifest{app, middle}, map[string]bool{
		"app.main": true, "middle.lib": true,
	})
	if !strings.Contains(res.ErrorFor("middle.lib"), "缺少依赖插件 base.lib") {
		t.Fatalf("middle 应报缺失: %v", res.Errors)
	}
	if !strings.Contains(res.ErrorFor("app.main"), "依赖 middle.lib 不可用") {
		t.Fatalf("错误应沿依赖传播: %v", res.Errors)
	}
}

func TestResolveDependenciesIndependentDeterministic(t *testing.T) {
	a := graphManifest("a.plugin", "1.0.0")
	z := graphManifest("z.plugin", "1.0.0")
	m := graphManifest("m.plugin", "1.0.0")
	res := ResolveDependencies([]Manifest{z, m, a}, map[string]bool{
		"z.plugin": true, "m.plugin": true, "a.plugin": true,
	})
	if strings.Join(res.Order, ",") != "a.plugin,m.plugin,z.plugin" {
		t.Fatalf("独立插件应按 id 稳定排序: %v", res.Order)
	}
}

// ---- Manager 集成 ----

func writePluginAt(t *testing.T, root string, m Manifest) {
	t.Helper()
	writePlugin(t, filepath.Join(root, m.ID), m)
}

func TestManagerEnableRequiresDependencies(t *testing.T) {
	root := t.TempDir()
	dep := validManifest()
	dep.ID = "com.example.dep"
	dep.Name = "依赖"
	dep.Actions = nil
	dep.Playbar = nil
	dep.Pages = nil
	dep.Settings = nil
	dep.Permissions = nil
	writePluginAt(t, root, dep)

	app := validManifest()
	app.ID = "com.example.app"
	app.Name = "应用"
	app.Actions = nil
	app.Playbar = nil
	app.Pages = nil
	app.Settings = nil
	app.Permissions = nil
	app.Dependencies = map[string]string{"com.example.dep": ">=1.0.0"}
	writePluginAt(t, root, app)

	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	if err := mgr.SetEnabled(app.ID, true); err == nil {
		t.Fatal("依赖未启用时应拒绝启用")
	} else {
		var depErr *DependencyError
		if !errors.As(err, &depErr) || !strings.Contains(depErr.Message, "需要启用依赖插件") {
			t.Fatalf("应为依赖错误，实际 %T: %v", err, err)
		}
	}
	if err := mgr.SetEnabled(dep.ID, true); err != nil {
		t.Fatalf("启用依赖: %v", err)
	}
	if err := mgr.SetEnabled(app.ID, true); err != nil {
		t.Fatalf("依赖启用后应可启用: %v", err)
	}
	active := mgr.ActiveEntries()
	if len(active) != 2 || active[0].Manifest.ID != dep.ID || active[1].Manifest.ID != app.ID {
		t.Fatalf("活动插件应按依赖顺序: %+v", active)
	}
}

func TestManagerDisableAndUninstallBlockedByDependents(t *testing.T) {
	root := t.TempDir()
	dep := validManifest()
	dep.ID = "com.example.dep"
	dep.Permissions = nil
	dep.Actions = nil
	dep.Playbar = nil
	dep.Pages = nil
	dep.Settings = nil
	writePluginAt(t, root, dep)
	app := validManifest()
	app.ID = "com.example.app"
	app.Permissions = nil
	app.Actions = nil
	app.Playbar = nil
	app.Pages = nil
	app.Settings = nil
	app.Dependencies = map[string]string{"com.example.dep": ">=1.0.0"}
	writePluginAt(t, root, app)
	mgr, _ := OpenManager(root)
	if err := mgr.SetEnabled(dep.ID, true); err != nil {
		t.Fatalf("启用依赖: %v", err)
	}
	if err := mgr.SetEnabled(app.ID, true); err != nil {
		t.Fatalf("启用应用: %v", err)
	}
	if err := mgr.SetEnabled(dep.ID, false); err == nil {
		t.Fatal("被依赖的插件不应允许停用")
	} else {
		var depErr *DependentsError
		if !errors.As(err, &depErr) || len(depErr.Dependents) != 1 || depErr.Dependents[0] != app.ID {
			t.Fatalf("停用错误不符: %v", err)
		}
	}
	if err := mgr.Uninstall(dep.ID); err == nil {
		t.Fatal("被依赖的插件不应允许卸载")
	}
	// 先卸载依赖者，再卸载依赖。
	if err := mgr.Uninstall(app.ID); err != nil {
		t.Fatalf("卸载依赖者: %v", err)
	}
	if err := mgr.Uninstall(dep.ID); err != nil {
		t.Fatalf("卸载依赖: %v", err)
	}
}

func TestManagerInstallDependencyPreflight(t *testing.T) {
	root := t.TempDir()
	mgr, _ := OpenManager(root)
	app := validManifest()
	app.ID = "com.example.app"
	app.Dependencies = map[string]string{"com.example.dep": ">=1.0.0"}
	src := filepath.Join(t.TempDir(), "app")
	writePlugin(t, src, app)
	if _, err := mgr.InstallDir(src); err == nil || !strings.Contains(err.Error(), "缺少依赖插件") {
		t.Fatalf("缺少必需依赖应拒绝安装: %v", err)
	}

	// 可选依赖缺失不阻断安装。
	optional := validManifest()
	optional.ID = "com.example.optional"
	optional.OptionalDependencies = map[string]string{"com.example.missing": ">=1.0.0"}
	optionalSrc := filepath.Join(t.TempDir(), "optional")
	writePlugin(t, optionalSrc, optional)
	if _, err := mgr.InstallDir(optionalSrc); err != nil {
		t.Fatalf("可选依赖缺失不应阻断安装: %v", err)
	}
}

func TestManagerInstallRejectsVersionAndConflict(t *testing.T) {
	root := t.TempDir()
	dep := validManifest()
	dep.ID = "com.example.dep"
	dep.Version = "1.0.0"
	dep.Permissions = nil
	dep.Actions = nil
	dep.Playbar = nil
	dep.Pages = nil
	dep.Settings = nil
	writePluginAt(t, root, dep)
	mgr, _ := OpenManager(root)

	app := validManifest()
	app.ID = "com.example.app"
	app.Dependencies = map[string]string{"com.example.dep": ">=2.0.0"}
	src := filepath.Join(t.TempDir(), "app")
	writePlugin(t, src, app)
	if _, err := mgr.InstallDir(src); err == nil || !strings.Contains(err.Error(), "要求 >=2.0.0") {
		t.Fatalf("版本不匹配应拒绝安装: %v", err)
	}

	conflict := validManifest()
	conflict.ID = "com.example.conflict"
	conflict.Conflicts = map[string]string{"com.example.dep": ">=1.0.0"}
	conflictSrc := filepath.Join(t.TempDir(), "conflict")
	writePlugin(t, conflictSrc, conflict)
	if _, err := mgr.InstallDir(conflictSrc); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("冲突应拒绝安装: %v", err)
	}
}

func TestManagerReloadDisablesBrokenDependencies(t *testing.T) {
	root := t.TempDir()
	dep := validManifest()
	dep.ID = "com.example.dep"
	dep.Permissions = nil
	dep.Actions = nil
	dep.Playbar = nil
	dep.Pages = nil
	dep.Settings = nil
	writePluginAt(t, root, dep)
	app := validManifest()
	app.ID = "com.example.app"
	app.Permissions = nil
	app.Actions = nil
	app.Playbar = nil
	app.Pages = nil
	app.Settings = nil
	app.Dependencies = map[string]string{"com.example.dep": ">=1.0.0"}
	writePluginAt(t, root, app)
	mgr, _ := OpenManager(root)
	if err := mgr.SetEnabled(dep.ID, true); err != nil {
		t.Fatalf("启用依赖: %v", err)
	}
	if err := mgr.SetEnabled(app.ID, true); err != nil {
		t.Fatalf("启用应用: %v", err)
	}
	// 模拟磁盘上依赖被手工删除。
	if err := os.RemoveAll(filepath.Join(root, dep.ID)); err != nil {
		t.Fatalf("删除依赖目录: %v", err)
	}
	mgr2, err := OpenManager(root)
	if err != nil {
		t.Fatalf("重开: %v", err)
	}
	entry, ok := mgr2.Get(app.ID)
	if !ok {
		t.Fatal("应用应仍在列表中")
	}
	if entry.Enabled {
		t.Fatal("依赖缺失后应用应自动停用")
	}
}

func TestManagerInstallRejectsPlatformMismatch(t *testing.T) {
	root := t.TempDir()
	mgr, _ := OpenManager(root)
	m := validManifest()
	other := "windows"
	if CurrentPlatform() == "windows" {
		other = "linux"
	}
	m.Platforms = []string{other}
	src := filepath.Join(t.TempDir(), "src")
	writePlugin(t, src, m)
	if _, err := mgr.InstallDir(src); err == nil || !strings.Contains(err.Error(), "仅支持") {
		t.Fatalf("平台不兼容应拒绝安装: %v", err)
	}
}

func TestManagerReloadDisablesPlatformIncompatible(t *testing.T) {
	root := t.TempDir()
	m := validManifest()
	other := "windows"
	if CurrentPlatform() == "windows" {
		other = "linux"
	}
	m.Platforms = []string{other}
	writePluginAt(t, root, m)
	state := `{"schema":1,"plugins":[{"id":"` + m.ID + `","enabled":true}]}`
	if err := os.WriteFile(filepath.Join(root, stateFileName), []byte(state), 0o600); err != nil {
		t.Fatalf("写 state: %v", err)
	}
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	entry, ok := mgr.Get(m.ID)
	if !ok {
		t.Fatal("插件应仍在列表")
	}
	if entry.Enabled {
		t.Fatal("平台不兼容的已装插件启动时应自动停用")
	}
}
