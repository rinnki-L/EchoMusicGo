package plugin

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestCopyFileRejectsNonRegular 钉住 copyFile 只接受普通文件，避免设备/FIFO
// 之类在安装复制时阻塞或读出不期望的内容。
func TestCopyFileRejectsNonRegular(t *testing.T) {
	src := t.TempDir()
	dst := filepath.Join(t.TempDir(), "out")
	if err := copyFile(src, dst); err == nil || !strings.Contains(err.Error(), "不是普通文件") {
		t.Fatalf("目录应被拒绝为普通文件错误，实际: %v", err)
	}
}
