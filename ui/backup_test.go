package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackupImportFailureNoticeSaysRolledBack(t *testing.T) {
	got := backupImportFailureNotice("插件重载失败")
	want := "导入备份失败：插件重载失败（已回滚设置与插件目录到导入前）"
	if got != want {
		t.Fatalf("失败文案 = %q, want %q", got, want)
	}
}

func TestReadBackupImportFileRejectsOversize(t *testing.T) {
	old := maxBackupImportFileBytes
	maxBackupImportFileBytes = 8
	t.Cleanup(func() { maxBackupImportFileBytes = old })

	path := filepath.Join(t.TempDir(), "backup.json")
	if err := os.WriteFile(path, []byte("0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readBackupImportFile(path); err == nil {
		t.Fatal("超过上限的备份文件应被拒绝")
	}

	maxBackupImportFileBytes = 64
	data, err := readBackupImportFile(path)
	if err != nil {
		t.Fatalf("上限内的文件应可读取: %v", err)
	}
	if string(data) != "0123456789abcdef" {
		t.Fatalf("读取内容 = %q", data)
	}
}
