package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func storageManifest(id string, withStorage bool) Manifest {
	m := validManifest()
	m.ID = id
	m.Name = id
	m.Actions = nil
	m.Playbar = nil
	m.Pages = nil
	m.Settings = nil
	m.Permissions = nil
	if withStorage {
		m.Permissions = []string{string(PermStorage)}
		m.Capabilities = []string{"storage"}
	}
	return m
}

func enabledStorageManager(t *testing.T, id string) (*Manager, string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := storageManifest(id, true)
	writePlugin(t, src, m)
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if err := mgr.SetPermissions(id, []string{string(PermStorage)}); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if err := mgr.SetEnabled(id, true); err != nil {
		t.Fatalf("启用: %v", err)
	}
	return mgr, root
}

func TestDataStoreCRUDAndPersistence(t *testing.T) {
	mgr, root := enabledStorageManager(t, "com.example.store")
	store, err := mgr.Data("com.example.store")
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	if err := store.Set("theme", map[string]any{"mode": "dark", "size": 14}); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := store.SetRaw("counter", json.RawMessage(`42`)); err != nil {
		t.Fatalf("SetRaw: %v", err)
	}
	raw, ok, err := store.Get("theme")
	if err != nil || !ok {
		t.Fatalf("Get: ok=%v err=%v", ok, err)
	}
	var theme map[string]any
	if err := json.Unmarshal(raw, &theme); err != nil || theme["mode"] != "dark" {
		t.Fatalf("Get 值不符: %s (%v)", raw, err)
	}
	keys, err := store.Keys()
	if err != nil {
		t.Fatalf("Keys: %v", err)
	}
	if strings.Join(keys, ",") != "counter,theme" {
		t.Fatalf("Keys 不符: %v", keys)
	}
	if _, ok, _ := store.Get("missing"); ok {
		t.Fatal("缺失键不应存在")
	}
	if deleted, err := store.Delete("counter"); err != nil || !deleted {
		t.Fatalf("Delete: %v %v", deleted, err)
	}
	if deleted, err := store.Delete("counter"); err != nil || deleted {
		t.Fatalf("重复 Delete 应返回 false: %v %v", deleted, err)
	}

	// 数据文件权限 0600；重开管理器后数据仍在。
	info, err := os.Stat(filepath.Join(root, dataDirName, "com.example.store", dataFileName))
	if err != nil {
		t.Fatalf("数据文件不存在: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("数据文件权限应为 0600，实际 %o", info.Mode().Perm())
	}
	mgr2, err := OpenManager(root)
	if err != nil {
		t.Fatalf("重开: %v", err)
	}
	if err := mgr2.SetPermissions("com.example.store", []string{string(PermStorage)}); err != nil {
		t.Fatalf("重开授权: %v", err)
	}
	if err := mgr2.SetEnabled("com.example.store", true); err != nil {
		t.Fatalf("重开启用: %v", err)
	}
	store2, err := mgr2.Data("com.example.store")
	if err != nil {
		t.Fatalf("重开 Data: %v", err)
	}
	if _, ok, err := store2.Get("theme"); err != nil || !ok {
		t.Fatalf("重开后数据丢失: ok=%v err=%v", ok, err)
	}
	if err := store2.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if keys, _ := store2.Keys(); len(keys) != 0 {
		t.Fatalf("Clear 后应为空: %v", keys)
	}
}

func TestDataStorePermissionGate(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	id := "com.example.nostore"
	writePlugin(t, src, storageManifest(id, false))
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if _, err := mgr.Data(id); err == nil {
		t.Fatal("未声明 storage 权限不应可访问数据")
	} else {
		var permErr *PermissionRequiredError
		if !errors.As(err, &permErr) {
			t.Fatalf("应为 PermissionRequiredError，实际 %T: %v", err, err)
		}
	}

	// 声明但未授权同样拒绝。
	root2 := t.TempDir()
	src2 := filepath.Join(t.TempDir(), "src2")
	id2 := "com.example.declared"
	writePlugin(t, src2, storageManifest(id2, true))
	mgr2, _ := OpenManager(root2)
	if _, err := mgr2.InstallDir(src2); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if _, err := mgr2.Data(id2); err == nil {
		t.Fatal("未授权 storage 不应可访问数据")
	}
	if err := mgr2.SetPermissions(id2, []string{string(PermStorage)}); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if _, err := mgr2.Data(id2); !errors.Is(err, ErrPluginInactive) {
		t.Fatalf("未启用应为 ErrPluginInactive，实际 %v", err)
	}
}

func TestDataStoreLimitsAndCorruption(t *testing.T) {
	mgr, root := enabledStorageManager(t, "com.example.limits")
	store, err := mgr.Data("com.example.limits")
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	if err := store.Set("bad key", 1); err == nil {
		t.Fatal("非法键应报错")
	}
	if err := store.SetRaw("bad", json.RawMessage(`{`)); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
	if err := store.Set("big", strings.Repeat("x", maxDataValueBytes)); err == nil {
		t.Fatal("超过单值上限应报错")
	}

	corrupt := filepath.Join(root, dataDirName, "com.example.corrupt", dataFileName)
	if err := os.MkdirAll(filepath.Dir(corrupt), 0o700); err != nil {
		t.Fatalf("建目录: %v", err)
	}
	if err := os.WriteFile(corrupt, []byte("{not-json"), 0o600); err != nil {
		t.Fatalf("写损坏文件: %v", err)
	}
	corruptID := "com.example.corrupt"
	src := filepath.Join(t.TempDir(), "src")
	writePlugin(t, src, storageManifest(corruptID, true))
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if err := mgr.SetPermissions(corruptID, []string{string(PermStorage)}); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if err := mgr.SetEnabled(corruptID, true); err != nil {
		t.Fatalf("启用: %v", err)
	}
	corruptStore, err := mgr.Data(corruptID)
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	if _, _, err := corruptStore.Get("x"); err == nil || !strings.Contains(err.Error(), "损坏") {
		t.Fatalf("损坏文件应报错且不静默清空: %v", err)
	}
	// 第一次失败后不能把 loaded 留在 true：第二次 Get 仍须报错，Set 必须
	// 报错而不是用空 map 覆盖原文件。
	if _, _, err := corruptStore.Get("x"); err == nil || !strings.Contains(err.Error(), "损坏") {
		t.Fatalf("第二次 Get 仍应报错，实际: %v", err)
	}
	if err := corruptStore.Set("x", 1); err == nil || !strings.Contains(err.Error(), "损坏") {
		t.Fatalf("损坏状态 Set 应报错，实际: %v", err)
	}
	if got, err := os.ReadFile(corrupt); err != nil || string(got) != "{not-json" {
		t.Fatalf("损坏文件被覆盖: %q err=%v", got, err)
	}
}

// TestDataStoreOversizeFileDoesNotOverwrite 钉住超过大小上限时同样保持未加载
// 状态：重复读取报错，写入不覆盖原文件。
func TestDataStoreOversizeFileDoesNotOverwrite(t *testing.T) {
	mgr, root := enabledStorageManager(t, "com.example.oversize")
	path := filepath.Join(root, dataDirName, "com.example.oversize", dataFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("建目录: %v", err)
	}
	if err := os.WriteFile(path, make([]byte, maxDataFileBytes+1), 0o600); err != nil {
		t.Fatalf("写超限文件: %v", err)
	}
	store, err := mgr.Data("com.example.oversize")
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if _, _, err := store.Get("x"); err == nil || !strings.Contains(err.Error(), "过大") {
			t.Fatalf("第 %d 次 Get 应报文件过大，实际: %v", attempt+1, err)
		}
	}
	if err := store.Set("x", 1); err == nil || !strings.Contains(err.Error(), "过大") {
		t.Fatalf("超限状态 Set 应报错，实际: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != maxDataFileBytes+1 {
		t.Fatalf("超限文件被覆盖: size=%v err=%v", info, err)
	}
}

func TestUninstallRemovesPluginData(t *testing.T) {
	mgr, root := enabledStorageManager(t, "com.example.purge")
	store, err := mgr.Data("com.example.purge")
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	if err := store.Set("k", "v"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	dir := filepath.Join(root, dataDirName, "com.example.purge")
	if err := mgr.Uninstall("com.example.purge"); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("卸载后应删除插件数据目录: %v", err)
	}
}

func TestRunActionProvidesStorageDir(t *testing.T) {
	requireUnix(t)
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	id := "com.example.cmdstore"
	m := validManifest()
	m.ID = id
	m.Permissions = []string{string(PermStorage), string(PermProcess)}
	m.Capabilities = []string{"storage", "process"}
	writePlugin(t, src, m)
	writeScript(t, src, "run.sh", `printf '%s' "$ECHO_PLUGIN_DATA"`)
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if err := mgr.SetPermissions(id, []string{string(PermStorage), string(PermProcess)}); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if err := mgr.SetEnabled(id, true); err != nil {
		t.Fatalf("启用: %v", err)
	}
	res, err := mgr.RunAction(t.Context(), id, "greet")
	if err != nil {
		t.Fatalf("RunAction: %v", err)
	}
	want := filepath.Join(root, dataDirName, id)
	if strings.TrimSpace(res.Stdout) != want {
		t.Fatalf("ECHO_PLUGIN_DATA 不符: %q，期望 %q", res.Stdout, want)
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Fatalf("数据目录应存在: %v", err)
	}
}
