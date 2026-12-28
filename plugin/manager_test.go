package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// writePlugin 把一个清单（JSON）写到 dir 下，可选附带一个普通文件。
func writePlugin(t *testing.T, dir string, m Manifest, extraFiles ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("序列化清单失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, manifestFileName), data, 0o600); err != nil {
		t.Fatalf("写清单失败: %v", err)
	}
	for _, name := range extraFiles {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("data"), 0o600); err != nil {
			t.Fatalf("写附加文件失败: %v", err)
		}
	}
}

func TestManagerInstallLifecycle(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := validManifest()
	writePlugin(t, src, m, "run.sh")

	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	if len(mgr.List()) != 0 {
		t.Fatal("新目录应为空")
	}

	entry, err := mgr.InstallDir(src)
	if err != nil {
		t.Fatalf("InstallDir: %v", err)
	}
	if entry.Enabled {
		t.Fatal("安装后应默认停用")
	}
	if entry.Active() {
		t.Fatal("未授权时不应活动")
	}
	if got := mgr.List(); len(got) != 1 || got[0].Manifest.ID != m.ID {
		t.Fatalf("List 不符: %+v", got)
	}

	// 启用前必须授权：应返回 AuthRequiredError 并列出缺失权限。
	if err := mgr.SetEnabled(m.ID, true); err == nil {
		t.Fatal("未授权启用应失败")
	} else {
		var authErr *AuthRequiredError
		if !errors.As(err, &authErr) {
			t.Fatalf("应为 AuthRequiredError，实际 %T: %v", err, err)
		}
		if len(authErr.Missing) != len(m.Permissions) {
			t.Fatalf("缺失权限数不符: %v", authErr.Missing)
		}
	}

	if err := mgr.SetPermissions(m.ID, []string{string(PermReadLibrary), string(PermProcess)}); err != nil {
		t.Fatalf("SetPermissions: %v", err)
	}
	if err := mgr.SetEnabled(m.ID, true); err != nil {
		t.Fatalf("授权后启用应成功: %v", err)
	}
	if e, _ := mgr.Get(m.ID); !e.Active() {
		t.Fatal("授权且启用后应为活动")
	}

	// 设置项。
	if err := mgr.SetSetting(m.ID, "show_badge", false); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if err := mgr.SetSetting(m.ID, "unknown", true); err == nil {
		t.Fatal("未声明设置项应报错")
	}

	// 重开管理器：状态应持久化。
	mgr2, err := OpenManager(root)
	if err != nil {
		t.Fatalf("重开失败: %v", err)
	}
	e2, ok := mgr2.Get(m.ID)
	if !ok {
		t.Fatal("重开后插件丢失")
	}
	if !e2.Enabled || !e2.Active() {
		t.Fatalf("启用状态未持久化: %+v", e2)
	}
	if v, ok := e2.SettingValue("show_badge"); !ok || v {
		t.Fatalf("设置值未持久化: v=%v ok=%v", v, ok)
	}

	// 扩展点聚合。
	if secs := mgr2.SettingsSections(); len(secs) != 1 || secs[0].PluginID != m.ID {
		t.Fatalf("SettingsSections 不符: %+v", secs)
	}
	if ws := mgr2.PlaybarWidgets(); len(ws) != 1 || ws[0].Widget.Label != "打开插件" {
		t.Fatalf("PlaybarWidgets 不符: %+v", ws)
	}
	if ps := mgr2.Pages(); len(ps) != 1 || ps[0].Page.ID != "help" {
		t.Fatalf("Pages 不符: %+v", ps)
	}

	// 卸载。
	if err := mgr2.Uninstall(m.ID); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if len(mgr2.List()) != 0 {
		t.Fatal("卸载后应为空")
	}
	if _, err := os.Stat(filepath.Join(root, m.ID)); !os.IsNotExist(err) {
		t.Fatal("卸载后目录应被删除")
	}
}

func TestManagerInstallDuplicate(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	writePlugin(t, src, validManifest())
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("首次安装: %v", err)
	}
	if _, err := mgr.InstallDir(src); !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("重复安装应为 ErrAlreadyInstalled，实际 %v", err)
	}
}

func TestManagerRejectsInvalidManifest(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	bad := validManifest()
	bad.Schema = 99
	writePlugin(t, src, bad)
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err == nil {
		t.Fatal("非法清单应拒绝安装")
	}
	if len(mgr.List()) != 0 {
		t.Fatal("非法清单不应留下条目")
	}
}

func TestManagerRevokeDisables(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := validManifest()
	writePlugin(t, src, m)
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if err := mgr.SetPermissions(m.ID, []string{string(PermReadLibrary), string(PermProcess)}); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if err := mgr.SetEnabled(m.ID, true); err != nil {
		t.Fatalf("启用: %v", err)
	}
	// 撤销一个权限：应自动停用。
	if err := mgr.SetPermissions(m.ID, []string{string(PermReadLibrary)}); err != nil {
		t.Fatalf("撤权: %v", err)
	}
	e, _ := mgr.Get(m.ID)
	if e.Enabled {
		t.Fatal("撤销必要权限后应自动停用")
	}
	if len(mgr.ActiveEntries()) != 0 {
		t.Fatal("停用后不应有活动插件")
	}
}

func TestManagerSetPermissionsUndeclared(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	writePlugin(t, src, validManifest())
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if err := mgr.SetPermissions("com.example.hello", []string{"filesystem"}); err == nil {
		t.Fatal("授权未声明的权限应报错")
	}
}

func TestManagerInstallSkipsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	base := t.TempDir()
	outside := filepath.Join(base, "secret.txt")
	if err := os.WriteFile(outside, []byte("SECRET"), 0o600); err != nil {
		t.Fatalf("写外部文件: %v", err)
	}
	src := filepath.Join(base, "src")
	writePlugin(t, src, validManifest())
	if err := os.Symlink(outside, filepath.Join(src, "leak.txt")); err != nil {
		t.Skipf("无法创建符号链接（跳过）: %v", err)
	}
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	// 符号链接应被跳过，不复制到目标目录。
	if _, err := os.Lstat(filepath.Join(root, "com.example.hello", "leak.txt")); !os.IsNotExist(err) {
		t.Fatalf("符号链接不应被复制: err=%v", err)
	}
}

func TestManagerReloadPicksUpDiskChanges(t *testing.T) {
	root := t.TempDir()
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(mgr.List()) != 0 {
		t.Fatal("新目录应为空")
	}
	m := validManifest()
	writePlugin(t, filepath.Join(root, m.ID), m)
	if err := mgr.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	list := mgr.List()
	if len(list) != 1 || list[0].Manifest.ID != m.ID {
		t.Fatalf("Reload 后应看到磁盘上的插件: %+v", list)
	}
}

func TestManagerUninstallMissing(t *testing.T) {
	mgr, _ := OpenManager(t.TempDir())
	if err := mgr.Uninstall("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("卸载不存在插件应为 ErrNotFound，实际 %v", err)
	}
}
