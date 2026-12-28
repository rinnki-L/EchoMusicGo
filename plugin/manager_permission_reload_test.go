package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReloadRebuildsGrantedFromManifest 钉住：重载时授权集合按当前清单重建，
// 清单删掉 process.execute/storage 后旧授权必须失效，RunAction/Data 都不能再用。
func TestReloadRebuildsGrantedFromManifest(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	id := "com.example.reloadperm"
	m := validManifest()
	m.ID = id
	m.Name = id
	m.Permissions = []string{string(PermReadLibrary), string(PermProcess), string(PermStorage)}
	m.Capabilities = []string{"process", "storage"}
	writePlugin(t, src, m, "run.sh")

	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if err := mgr.SetPermissions(id, m.Permissions); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if err := mgr.SetEnabled(id, true); err != nil {
		t.Fatalf("启用: %v", err)
	}

	// 模拟插件更新后清单删权限：直接改写已安装目录的 plugin.json 再重开。
	m.Permissions = []string{string(PermReadLibrary)}
	m.Capabilities = nil
	writePlugin(t, filepath.Join(root, id), m)
	mgr2, err := OpenManager(root)
	if err != nil {
		t.Fatalf("重开: %v", err)
	}
	entry, ok := mgr2.Get(id)
	if !ok {
		t.Fatal("重开后插件丢失")
	}
	if entry.HasPermission(string(PermProcess)) || entry.HasPermission(string(PermStorage)) {
		t.Fatalf("清单已删权限但授权仍在: %v", entry.Granted)
	}
	if got := entry.Granted[string(PermReadLibrary)]; !got {
		t.Fatalf("仍声明的 read:library 授权不应丢失: %v", entry.Granted)
	}
	if _, err := mgr2.RunAction(context.Background(), id, "greet"); err == nil ||
		!strings.Contains(err.Error(), string(PermProcess)) {
		t.Fatalf("旧 process.execute 授权仍可运行动作: err=%v", err)
	}
	if _, err := mgr2.Data(id); err == nil {
		t.Fatal("旧 storage 授权仍可访问数据")
	} else {
		var permErr *PermissionRequiredError
		if !errors.As(err, &permErr) {
			t.Fatalf("应为 PermissionRequiredError，实际 %T: %v", err, err)
		}
	}
	state, err := os.ReadFile(filepath.Join(root, stateFileName))
	if err != nil {
		t.Fatalf("读 state.json: %v", err)
	}
	for _, gone := range []string{string(PermProcess), string(PermStorage)} {
		if strings.Contains(string(state), gone) {
			t.Fatalf("state.json 仍持久化旧授权 %q: %s", gone, state)
		}
	}
}
