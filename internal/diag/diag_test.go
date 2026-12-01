package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactCoversCredentials(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"GET https://api.example.com/x?token=abc123 done", "https://"},
		{"authorization: Bearer abc.def", "Bearer"},
		{"token=supersecret value", "supersecret"},
		{"secret: hunter2 here", "hunter2"},
	}
	for _, tc := range cases {
		got := Redact(tc.in)
		if strings.Contains(got, tc.want) {
			t.Fatalf("Redact(%q) 仍含 %q: %q", tc.in, tc.want, got)
		}
		if !strings.Contains(got, "[redacted]") && !strings.Contains(got, "[url]") {
			t.Fatalf("Redact(%q) 没有留下脱敏占位符: %q", tc.in, got)
		}
	}
}

func TestRedactKeepsPlainMessage(t *testing.T) {
	in := "保存默认音质失败: 网络连接失败"
	if got := Redact(in); got != in {
		t.Fatalf("普通文案不应被改写: %q", got)
	}
}

func TestRedactCapsLength(t *testing.T) {
	in := strings.Repeat("a", 20000)
	got := Redact(in)
	if len(got) > 8300 {
		t.Fatalf("超长消息未截断: %d", len(got))
	}
}

func withTempBase(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := baseDirOverride
	baseDirOverride = dir
	t.Cleanup(func() { baseDirOverride = old })
	return dir
}

func TestBaseDirOverride(t *testing.T) {
	dir := withTempBase(t)
	got, err := BaseDir()
	if err != nil || got != dir {
		t.Fatalf("BaseDir=%q err=%v, want %q", got, err, dir)
	}
	logDir, err := LogDir()
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(logDir); err != nil || !info.IsDir() {
		t.Fatalf("LogDir 未创建: %q %v", logDir, err)
	}
}

func TestSafeTarget(t *testing.T) {
	if got := safeTarget("ui/页面!.go"); got != "ui.go" {
		t.Fatalf("safeTarget=%q", got)
	}
	if got := safeTarget(strings.Repeat("x", 200)); len(got) != 80 {
		t.Fatalf("safeTarget 长度=%d", len(got))
	}
}

func TestPlatformNonEmpty(t *testing.T) {
	if Platform() == "" {
		t.Fatal("Platform 不应为空")
	}
}

func TestCrashRecordRoundTrip(t *testing.T) {
	withTempBase(t)
	r, err := RecordCrash("panic", "token=abc https://x.test/y?sign=zz", "stack line\nmain()")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.Message, "abc") || strings.Contains(r.Message, "https://") {
		t.Fatalf("崩溃记录泄露凭证: %q", r.Message)
	}
	if r.Version == "" || r.Platform == "" || r.ID == "" {
		t.Fatalf("记录字段缺失: %+v", r)
	}
	list, err := ListCrashes()
	if err != nil || len(list) != 1 || list[0].ID != r.ID {
		t.Fatalf("ListCrashes=%+v err=%v", list, err)
	}
	if list[0].KindText() != "程序崩溃" {
		t.Fatalf("KindText=%q", list[0].KindText())
	}
	path := filepath.Join(CrashDirOrFatal(t), r.ID+".json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("崩溃记录权限=%o", info.Mode().Perm())
	}
}

func CrashDirOrFatal(t *testing.T) string {
	t.Helper()
	dir, err := CrashDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
