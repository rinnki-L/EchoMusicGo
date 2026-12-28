package services

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"probe/store"
)

func writePluginFile(t *testing.T, root, rel, content string) {
	t.Helper()
	writePluginFileMode(t, root, rel, content, 0o600)
}

func writePluginFileMode(t *testing.T, root, rel, content string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读文件失败 %s: %v", path, err)
	}
	return string(b)
}

// 备份包含插件目录 + state，导入后原样恢复。
func TestBackupPluginsRoundTrip(t *testing.T) {
	srcStore := seedStore(t)
	srcPlugins := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, srcPlugins, "demo/plugin.json", `{"id":"demo","name":"Demo"}`)
	writePluginFile(t, srcPlugins, "demo/lib/run.js", "console.log(1)")
	writePluginFile(t, srcPlugins, "state.json", `{"schema":1,"plugins":[{"id":"demo","enabled":true}]}`)

	exporter := NewBackup(srcStore)
	exporter.SetPluginRoot(srcPlugins)
	data, err := exporter.Export("")
	if err != nil {
		t.Fatal(err)
	}

	dstPlugins := filepath.Join(t.TempDir(), "plugins")
	dstStore := openStore(t)
	importer := NewBackup(dstStore)
	importer.SetPluginRoot(dstPlugins)
	if err := importer.Import(data, ""); err != nil {
		t.Fatal(err)
	}
	if got := readFileString(t, filepath.Join(dstPlugins, "demo", "plugin.json")); got != `{"id":"demo","name":"Demo"}` {
		t.Fatalf("plugin.json=%q", got)
	}
	if got := readFileString(t, filepath.Join(dstPlugins, "demo", "lib", "run.js")); got != "console.log(1)" {
		t.Fatalf("run.js=%q", got)
	}
	if got := readFileString(t, filepath.Join(dstPlugins, "state.json")); got != `{"schema":1,"plugins":[{"id":"demo","enabled":true}]}` {
		t.Fatalf("state.json=%q", got)
	}
}

// 恢复时若插件根已存在旧内容，应被整体替换（不残留旧文件）。
func TestBackupPluginsRestoreReplaces(t *testing.T) {
	srcStore := seedStore(t)
	srcPlugins := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, srcPlugins, "demo/plugin.json", `{"id":"demo"}`)
	exporter := NewBackup(srcStore)
	exporter.SetPluginRoot(srcPlugins)
	data, err := exporter.Export("")
	if err != nil {
		t.Fatal(err)
	}

	dstPlugins := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, dstPlugins, "stale/old.json", "old")
	dstStore := openStore(t)
	importer := NewBackup(dstStore)
	importer.SetPluginRoot(dstPlugins)
	if err := importer.Import(data, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dstPlugins, "stale", "old.json")); !os.IsNotExist(err) {
		t.Fatal("恢复后旧插件目录应被替换")
	}
	if _, err := os.Stat(filepath.Join(dstPlugins, "demo", "plugin.json")); err != nil {
		t.Fatalf("新插件文件缺失: %v", err)
	}
}

// 配置了插件根但备份不含插件时，不应清空现有插件目录。
func TestBackupPluginsAbsentDoesNotWipe(t *testing.T) {
	srcStore := seedStore(t)
	data, err := NewBackup(srcStore).Export("") // 未 SetPluginRoot -> 不含插件
	if err != nil {
		t.Fatal(err)
	}
	dstPlugins := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, dstPlugins, "demo/plugin.json", "{}")
	dstStore := openStore(t)
	importer := NewBackup(dstStore)
	importer.SetPluginRoot(dstPlugins)
	if err := importer.Import(data, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dstPlugins, "demo", "plugin.json")); err != nil {
		t.Fatal("备份不含插件时不应动现有插件目录")
	}
}

func TestRecoverPluginRestore(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	// 无 journal：直接返回。
	if err := RecoverPluginRestore(root); err != nil {
		t.Fatalf("无 journal 应返回 nil：%v", err)
	}

	// moved 阶段：root 已挪到 backup，stage 尚未安装 -> 应还原 backup 到 root。
	stage := filepath.Join(t.TempDir(), "stage")
	_ = os.MkdirAll(filepath.Join(stage), 0o700)
	backup := root + ".restore-prev-x"
	writePluginFile(t, backup, "plugin.json", "old")
	j := restoreJournal{Root: root, Stage: stage, Backup: backup, Phase: "moved"}
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	if err := RecoverPluginRestore(root); err != nil {
		t.Fatal(err)
	}
	if got := readFileString(t, filepath.Join(root, "plugin.json")); got != "old" {
		t.Fatalf("moved 恢复失败：%q", got)
	}
	if _, err := os.Stat(restoreJournalPath(root)); !os.IsNotExist(err) {
		t.Fatal("journal 应被删除")
	}

	// installed 阶段：backup 残留应被清理。
	backup2 := root + ".restore-prev-y"
	writePluginFile(t, backup2, "old.json", "x")
	j2 := restoreJournal{Root: root, Stage: stage, Backup: backup2, Phase: "installed"}
	if err := writeRestoreJournal(root, j2); err != nil {
		t.Fatal(err)
	}
	if err := RecoverPluginRestore(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup2); !os.IsNotExist(err) {
		t.Fatal("installed 后 backup 应被清理")
	}
}

func TestRestorePluginsRejectsTraversal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	err := restorePlugins(root, []backupFile{{Path: "../evil.json", Data: []byte("x")}}, nil)
	if err == nil {
		t.Fatal("路径穿越应被拒绝")
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(root), "evil.json")); !os.IsNotExist(statErr) {
		t.Fatal("不应写出越界文件")
	}
}

func TestCapturePluginsSkipsSymlink(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, root, "a/plugin.json", "{}")
	if err := os.Symlink(filepath.Join(root, "a"), filepath.Join(root, "link")); err != nil {
		t.Skip("无法创建符号链接:", err)
	}
	bk, err := capturePlugins(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range bk.Files {
		if f.Path == "link/plugin.json" || len(f.Path) >= 5 && f.Path[:5] == "link/" {
			t.Fatalf("不应包含符号链接内容：%s", f.Path)
		}
	}
}

func TestSafeRelPath(t *testing.T) {
	ok := []string{"a.json", "demo/plugin.json", "demo/lib/run.js"}
	for _, p := range ok {
		if !safeRelPath(p) {
			t.Errorf("%q 应被接受", p)
		}
	}
	bad := []string{"", "/abs", "../up", "a/../b", "a//b", "a\\b", "a/./b"}
	for _, p := range bad {
		if safeRelPath(p) {
			t.Errorf("%q 应被拒绝", p)
		}
	}
}

// 备份不含插件时，payload.Plugins 为 nil，旧测试路径不受影响。
func TestBackupWithoutPluginRootHasNoPluginsField(t *testing.T) {
	src := seedStore(t)
	data, err := NewBackup(src).Export("")
	if err != nil {
		t.Fatal(err)
	}
	// 明文备份的 data 是 payload JSON；未配置插件根时不应出现 plugins 键。
	var env struct {
		Data []byte `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(env.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["plugins"]; ok {
		t.Fatal("未配置插件根时不应出现 plugins 字段")
	}
}

// journal 在 root→backup 之后、phase=moved 落盘失败时，必须立刻把旧目录
// 还原回 root，不能留下 root 缺失 + backup 孤儿。
func TestRestorePluginsJournalFailureRollsBack(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, root, "demo/plugin.json", "old")

	orig := writeRestoreJournalFunc
	t.Cleanup(func() { writeRestoreJournalFunc = orig })
	writeRestoreJournalFunc = func(j restoreJournal) error {
		if j.Phase == "moved" {
			return errors.New("inject journal failure")
		}
		return writeRestoreJournal(j.Root, j)
	}

	err := restorePlugins(root, []backupFile{{Path: "demo/plugin.json", Data: []byte("new"), Mode: 0o600}}, nil)
	if err == nil {
		t.Fatal("注入 journal 失败后 restorePlugins 应返回错误")
	}
	if got := readFileString(t, filepath.Join(root, "demo", "plugin.json")); got != "old" {
		t.Fatalf("失败后旧目录未还原：%q", got)
	}
	if _, statErr := os.Stat(restoreJournalPath(root)); !os.IsNotExist(statErr) {
		t.Fatal("失败后 journal 应被清理")
	}
	if backups, _ := filepath.Glob(root + restoreBackupSuffix + "*"); len(backups) != 0 {
		t.Fatalf("失败后不应留下 backup 孤儿：%v", backups)
	}
	if stages, _ := filepath.Glob(filepath.Join(filepath.Dir(root), "."+filepath.Base(root)+".stage-*")); len(stages) != 0 {
		t.Fatalf("失败后不应留下 stage：%v", stages)
	}
}

// 模拟在 root→backup 之后、phase=moved 落盘前崩溃：journal 仍是 staged，
// 恢复必须把 backup 还原回 root，而不是只删 stage 后留空。
func TestRecoverPluginRestoreStagedAfterRename(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "plugins")
	backup := root + restoreBackupSuffix + "crash"
	stage := filepath.Join(base, ".plugins.stage-crash")
	writePluginFile(t, backup, "demo/plugin.json", "old")
	writePluginFile(t, stage, "demo/plugin.json", "new")

	j := restoreJournal{Root: root, Stage: stage, Backup: backup, Phase: "staged"}
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	if err := RecoverPluginRestore(root); err != nil {
		t.Fatal(err)
	}
	if got := readFileString(t, filepath.Join(root, "demo", "plugin.json")); got != "old" {
		t.Fatalf("staged 恢复应为旧内容，实际 %q", got)
	}
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Fatal("stage 应被清理")
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("backup 应已还原")
	}
	if _, err := os.Stat(restoreJournalPath(root)); !os.IsNotExist(err) {
		t.Fatal("journal 应被清理")
	}
}

// moved 阶段重入必须幂等：上次已把 backup 改回 root、只差删 journal 时，
// 再次启动不能把刚恢复好的 root 删掉。
func TestRecoverPluginRestoreMovedIsIdempotent(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "plugins")
	writePluginFile(t, root, "demo/plugin.json", "restored")
	backup := root + restoreBackupSuffix + "already-restored"
	j := restoreJournal{Root: root, Stage: filepath.Join(base, ".plugins.stage-gone"), Backup: backup, Phase: "moved"}
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	if err := RecoverPluginRestore(root); err != nil {
		t.Fatal(err)
	}
	if got := readFileString(t, filepath.Join(root, "demo", "plugin.json")); got != "restored" {
		t.Fatalf("重入恢复删掉了现有 root：%q", got)
	}
	if _, err := os.Stat(restoreJournalPath(root)); !os.IsNotExist(err) {
		t.Fatal("journal 应被清理")
	}
}

// commit 成功、删 backup/journal 前崩溃：journal 为 committed，必须保留
// 新 root，只清理旧 backup，不能把成功导入静默回滚。
func TestRecoverPluginRestoreCommittedKeepsNewRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "plugins")
	backup := root + restoreBackupSuffix + "committed"
	writePluginFile(t, root, "demo/plugin.json", "new")
	writePluginFile(t, backup, "demo/plugin.json", "old")
	j := restoreJournal{Root: root, Stage: filepath.Join(base, ".plugins.stage-gone"), Backup: backup, Phase: "committed"}
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	if err := RecoverPluginRestore(root); err != nil {
		t.Fatal(err)
	}
	if got := readFileString(t, filepath.Join(root, "demo", "plugin.json")); got != "new" {
		t.Fatalf("committed 恢复应保留新内容，实际 %q", got)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("committed 后旧 backup 应清理")
	}
}

// 提交失败回滚过程中崩溃：journal 可能是 installed/rollingback，root 可能
// 已被删或只剩残目录；再次启动必须从 backup 还原旧插件根，不能删 backup。
func TestRecoverPluginRestoreInstalledDuringRollback(t *testing.T) {
	for _, phase := range []string{"installed", "rollingback"} {
		t.Run(phase, func(t *testing.T) {
			base := t.TempDir()
			root := filepath.Join(base, "plugins")
			backup := root + restoreBackupSuffix + "rollback"
			writePluginFile(t, backup, "demo/plugin.json", "old")
			// 模拟删 root 后、rename backup 前崩溃：root 只剩半截目录。
			writePluginFile(t, root, "residual.txt", "partial")
			j := restoreJournal{Root: root, Stage: filepath.Join(base, ".plugins.stage-gone"), Backup: backup, Phase: phase}
			if err := writeRestoreJournal(root, j); err != nil {
				t.Fatal(err)
			}
			if err := RecoverPluginRestore(root); err != nil {
				t.Fatal(err)
			}
			if got := readFileString(t, filepath.Join(root, "demo", "plugin.json")); got != "old" {
				t.Fatalf("未从 backup 还原旧插件根：%q", got)
			}
			if _, err := os.Stat(filepath.Join(root, "residual.txt")); !os.IsNotExist(err) {
				t.Fatal("残目录应被清理")
			}
			if _, err := os.Stat(backup); !os.IsNotExist(err) {
				t.Fatal("backup 应已改名")
			}
		})
	}
}

// 插件管理器重载失败（事务提交点失败）时，插件根必须和偏好一起回滚。
func TestRestorePluginsCommitFailureRollsBack(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, root, "demo/plugin.json", "old")
	commitErr := errors.New("reload failed")
	err := restorePlugins(root, []backupFile{{Path: "demo/plugin.json", Data: []byte("new"), Mode: 0o600}}, func() error {
		return commitErr
	})
	if !errors.Is(err, commitErr) {
		t.Fatalf("应返回提交错误，实际 %v", err)
	}
	if got := readFileString(t, filepath.Join(root, "demo", "plugin.json")); got != "old" {
		t.Fatalf("提交失败后插件根未回滚：%q", got)
	}
	if _, statErr := os.Stat(restoreJournalPath(root)); !os.IsNotExist(statErr) {
		t.Fatal("提交失败后 journal 应被清理")
	}
	if backups, _ := filepath.Glob(root + restoreBackupSuffix + "*"); len(backups) != 0 {
		t.Fatalf("提交失败后不应留下 backup：%v", backups)
	}
}

// journal 丢失但 root 缺失、只剩 .restore-prev-* 时也要能自愈。
func TestRecoverPluginRestoreOrphanBackupWithoutJournal(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "plugins")
	backup := root + restoreBackupSuffix + "orphan"
	writePluginFile(t, backup, "demo/plugin.json", "old")
	if err := RecoverPluginRestore(root); err != nil {
		t.Fatal(err)
	}
	if got := readFileString(t, filepath.Join(root, "demo", "plugin.json")); got != "old" {
		t.Fatalf("孤儿 backup 未还原：%q", got)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("backup 应已改名")
	}
}

// 可执行插件文件的权限要随备份保留，导入后还能直接执行。
func TestBackupPluginsPreservesExecutableMode(t *testing.T) {
	srcStore := seedStore(t)
	srcPlugins := filepath.Join(t.TempDir(), "plugins")
	script := "#!/bin/sh\necho plugin-ok\n"
	writePluginFileMode(t, srcPlugins, "demo/plugin.json", `{"id":"demo"}`, 0o600)
	writePluginFileMode(t, srcPlugins, "demo/run.sh", script, 0o755)

	exporter := NewBackup(srcStore)
	exporter.SetPluginRoot(srcPlugins)
	data, err := exporter.Export("")
	if err != nil {
		t.Fatal(err)
	}
	dstPlugins := filepath.Join(t.TempDir(), "plugins")
	importer := NewBackup(openStore(t))
	importer.SetPluginRoot(dstPlugins)
	if err := importer.Import(data, ""); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dstPlugins, "demo", "run.sh")
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("可执行位丢失：mode=%v", info.Mode().Perm())
	}
	if runtime.GOOS == "windows" {
		return
	}
	out, err := exec.Command(dest).CombinedOutput()
	if err != nil {
		t.Fatalf("恢复后的插件脚本无法运行: %v (%s)", err, out)
	}
	if string(out) != "plugin-ok\n" {
		t.Fatalf("脚本输出 = %q", out)
	}
}

// 导入含插件备份时，插件管理器重载失败必须同时回滚偏好与插件根。
func TestBackupImportPluginReloadFailureRollsBackAll(t *testing.T) {
	srcStore := seedStore(t)
	srcPlugins := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, srcPlugins, "demo/plugin.json", "new")
	exporter := NewBackup(srcStore)
	exporter.SetPluginRoot(srcPlugins)
	data, err := exporter.Export("")
	if err != nil {
		t.Fatal(err)
	}

	dstStore := seedStore(t)
	dstPlugins := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, dstPlugins, "demo/plugin.json", "old")
	importer := NewBackup(dstStore)
	importer.SetPluginRoot(dstPlugins)
	importer.SetPluginReload(func() error { return errors.New("reload failed") })
	if err := importer.Import(data, ""); err == nil {
		t.Fatal("插件重载失败应使导入失败")
	}
	if got := readFileString(t, filepath.Join(dstPlugins, "demo", "plugin.json")); got != "old" {
		t.Fatalf("导入失败后插件根未回滚：%q", got)
	}
	prefs, err := store.LoadPreferences(dstStore)
	if err != nil || prefs.Volume != 0.42 {
		t.Fatalf("导入失败后偏好未回滚: %+v err=%v", prefs, err)
	}
}

// 导入含插件的备份后要触发插件管理器重载回调。
func TestBackupImportReloadsPluginManager(t *testing.T) {
	srcStore := seedStore(t)
	srcPlugins := filepath.Join(t.TempDir(), "plugins")
	writePluginFile(t, srcPlugins, "demo/plugin.json", `{"id":"demo"}`)
	exporter := NewBackup(srcStore)
	exporter.SetPluginRoot(srcPlugins)
	data, err := exporter.Export("")
	if err != nil {
		t.Fatal(err)
	}
	dstPlugins := filepath.Join(t.TempDir(), "plugins")
	importer := NewBackup(openStore(t))
	importer.SetPluginRoot(dstPlugins)
	reloaded := 0
	importer.SetPluginReload(func() error {
		reloaded++
		return nil
	})
	if err := importer.Import(data, ""); err != nil {
		t.Fatal(err)
	}
	if reloaded != 1 {
		t.Fatalf("插件重载回调次数 = %d, want 1", reloaded)
	}
}
