package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 防的回归：数据集名校验从「白名单」退化成简单字符串替换，导致 ../、
// 反斜杠或绝对路径把文件写到存储目录之外。
func TestDatasetNamesRejectTraversalVariants(t *testing.T) {
	st := openTemp(t)
	bad := []string{
		"..", ".", "../evil", "..\\evil", `..\evil`,
		"/etc/passwd", `C:\Windows\win.ini`, "a/b", `a\b`,
		"device/../credentials", "device..json", "device\x00", "device\n",
		strings.Repeat("a", 65), ".hidden", "-flag",
	}
	for _, name := range bad {
		if _, err := st.path(name); err == nil {
			t.Errorf("数据集名 %q 应被拒绝", name)
		}
		if err := st.Write(name, Device{}, false); err == nil {
			t.Errorf("Write(%q) 应失败", name)
		}
		if err := st.Remove(name); err == nil {
			t.Errorf("Remove(%q) 应失败", name)
		}
	}
	// 合法名字只能落在存储目录内部，且固定 .json 后缀。
	path, err := st.path("device-2_ok")
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Clean(st.Dir()) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(path), wantDir) || filepath.Ext(path) != ".json" {
		t.Fatalf("合法路径越界: %q (dir=%q)", path, st.Dir())
	}
}
