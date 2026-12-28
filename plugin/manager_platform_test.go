package plugin

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestSetEnabledRejectsUnsupportedPlatform 钉住：从别的系统拷来的不兼容插件
// 即使 state 里曾启用，也不能重新 SetEnabled(true) 进 ActiveEntries。
func TestSetEnabledRejectsUnsupportedPlatform(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := validManifest()
	writePlugin(t, src, m)
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if err := mgr.SetPermissions(m.ID, []string{string(PermReadLibrary), string(PermProcess)}); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if err := mgr.SetEnabled(m.ID, true); err != nil {
		t.Fatalf("启用: %v", err)
	}

	other := "windows"
	if CurrentPlatform() == "windows" {
		other = "linux"
	}
	m.Platforms = []string{other}
	writePlugin(t, filepath.Join(root, m.ID), m)
	mgr2, err := OpenManager(root)
	if err != nil {
		t.Fatalf("重开: %v", err)
	}
	entry, _ := mgr2.Get(m.ID)
	if entry.Enabled {
		t.Fatal("平台不兼容插件重载后应自动停用")
	}
	if err := mgr2.SetEnabled(m.ID, true); err == nil || !strings.Contains(err.Error(), "仅支持") {
		t.Fatalf("平台不兼容插件启用应返回明确错误，实际: %v", err)
	}
	entry, _ = mgr2.Get(m.ID)
	if entry.Active() {
		t.Fatal("平台不兼容插件不应 Active")
	}
	if len(mgr2.ActiveEntries()) != 0 {
		t.Fatal("平台不兼容插件不应进入 ActiveEntries")
	}
}
