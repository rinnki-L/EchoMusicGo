package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writePluginFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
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
	err := restorePlugins(root, []backupFile{{Path: "../evil.json", Data: []byte("x")}})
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
