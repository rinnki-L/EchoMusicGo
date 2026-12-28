package plugin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func stagingNames(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("读插件根目录: %v", err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && len(e.Name()) >= len(stagingPrefix) && e.Name()[:len(stagingPrefix)] == stagingPrefix {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestInstallDirPublishesAtomically(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := validManifest()
	writePlugin(t, src, m, "asset.txt")
	mgr, _ := OpenManager(root)
	entry, err := mgr.InstallDir(src)
	if err != nil {
		t.Fatalf("安装: %v", err)
	}
	if entry.Manifest.ID != m.ID {
		t.Fatalf("返回条目不符: %+v", entry)
	}
	if _, err := os.Stat(filepath.Join(root, m.ID, "asset.txt")); err != nil {
		t.Fatalf("插件文件未发布: %v", err)
	}
	if names := stagingNames(t, root); len(names) != 0 {
		t.Fatalf("成功后不应残留暂存目录: %v", names)
	}
}

func TestInstallDirFailureLeavesNoArtifacts(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := validManifest()
	writePlugin(t, src, m)
	for i := 0; i <= maxPluginFiles; i++ {
		if err := os.WriteFile(filepath.Join(src, fmt.Sprintf("f%03d", i)), []byte("x"), 0o600); err != nil {
			t.Fatalf("写文件 %d: %v", i, err)
		}
	}
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err == nil {
		t.Fatal("超文件数应拒绝安装")
	}
	if _, err := os.Stat(filepath.Join(root, m.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("失败后不应有目标目录: %v", err)
	}
	if names := stagingNames(t, root); len(names) != 0 {
		t.Fatalf("失败后不应残留暂存目录: %v", names)
	}
	if len(mgr.List()) != 0 {
		t.Fatal("失败后不应有插件条目")
	}
}

func TestOpenManagerCleansStaleStaging(t *testing.T) {
	root := t.TempDir()
	stale := filepath.Join(root, stagingPrefix+"dead-123")
	if err := os.MkdirAll(stale, 0o700); err != nil {
		t.Fatalf("建暂存目录: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stale, "junk"), []byte("x"), 0o600); err != nil {
		t.Fatalf("写暂存文件: %v", err)
	}
	if _, err := OpenManager(root); err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("启动时应清理遗留暂存目录: %v", err)
	}
}

func TestOpenManagerRecoversInterruptedUpdate(t *testing.T) {
	root := t.TempDir()
	m := validManifest()
	src := filepath.Join(root, m.ID)
	writePlugin(t, src, m, "asset.txt")
	backup := filepath.Join(root, updateBackupPrefix+m.ID+"-dead")
	if err := os.Rename(src, backup); err != nil {
		t.Fatalf("模拟更新中断: %v", err)
	}
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	if len(mgr.List()) != 1 {
		t.Fatalf("应恢复插件条目: %+v", mgr.List())
	}
	if _, err := os.Stat(filepath.Join(root, m.ID, "asset.txt")); err != nil {
		t.Fatalf("旧插件目录应恢复到原位置: %v", err)
	}
	if _, err := os.Stat(backup); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("恢复后备份目录应删除: %v", err)
	}
}

func TestOpenManagerDropsStaleUpdateBackup(t *testing.T) {
	root := t.TempDir()
	m := validManifest()
	writePlugin(t, filepath.Join(root, m.ID), m, "asset.txt")
	stale := filepath.Join(root, updateBackupPrefix+m.ID+"-dead")
	if err := os.MkdirAll(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenManager(root); err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("新目录已存在时应删除旧备份: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, m.ID, "asset.txt")); err != nil {
		t.Fatalf("现有插件不应受影响: %v", err)
	}
}

func TestHashPluginTreeDetectsMutation(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	writePlugin(t, src, validManifest(), "asset.txt")
	before, err := hashPluginTree(src)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	staging := filepath.Join(t.TempDir(), "staging")
	if err := copyPluginTree(src, staging); err != nil {
		t.Fatalf("copy: %v", err)
	}
	copied, err := hashPluginTree(staging)
	if err != nil || copied != before {
		t.Fatalf("复制后摘要应一致: %v %q %q", err, before, copied)
	}
	if err := os.WriteFile(filepath.Join(staging, "asset.txt"), []byte("changed"), 0o600); err != nil {
		t.Fatalf("改写副本: %v", err)
	}
	changed, err := hashPluginTree(staging)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if changed == before {
		t.Fatal("内容变化应改变摘要")
	}
	if _, err := verifyStagedPluginTree(staging, before, validManifest()); !errors.Is(err, errInstallSourceChanged) {
		t.Fatalf("摘要不符应判为源变化，实际 %v", err)
	}
}
