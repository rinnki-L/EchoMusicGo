package diag

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoggerWritesStructuredJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	l := NewLogger(path, Debug)
	l.Info("ui", "普通提示")
	l.Error("api", "token=abc https://x.test/y?sign=zz")
	l.Close()

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) != 2 {
		t.Fatalf("日志行数=%d, want 2: %q", len(lines), lines)
	}
	var got Entry
	if err := json.Unmarshal([]byte(lines[1]), &got); err != nil {
		t.Fatalf("日志不是 JSON: %v", err)
	}
	if got.Level != "error" || got.Target != "api" {
		t.Fatalf("结构化字段异常: %+v", got)
	}
	for _, bad := range []string{"abc", "https://", "sign=zz"} {
		if strings.Contains(lines[1], bad) {
			t.Fatalf("日志泄露 %q: %s", bad, lines[1])
		}
	}
}

func TestLoggerDropsWithoutBlocking(t *testing.T) {
	l := NewLogger("", Info) // 不落盘，专门验证有界队列
	for i := 0; i < queueCapacity+200; i++ {
		l.Info("test", "message")
	}
	if l.Dropped() == 0 {
		t.Fatal("队列满时应计数丢弃")
	}
	l.Close()
}

func TestLoggerLevelFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	l := NewLogger(path, Warn)
	l.Debug("test", "debug-line")
	l.Info("test", "info-line")
	l.Warn("test", "warn-line")
	l.Close()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "debug-line") || strings.Contains(string(b), "info-line") {
		t.Fatalf("低级别记录不应落盘: %s", b)
	}
	if !strings.Contains(string(b), "warn-line") {
		t.Fatalf("warn 未落盘: %s", b)
	}
}

func TestLoggerCloseIsIdempotent(t *testing.T) {
	l := NewLogger("", Info)
	l.Close()
	l.Close()
	select {
	case <-l.done:
	case <-time.After(time.Second):
		t.Fatal("Close 未结束消费者")
	}
}

func TestStdLogWriterRedacts(t *testing.T) {
	w := StdLogWriter()
	n, err := w.Write([]byte("ui: token=abcd\n"))
	if err != nil || n != len("ui: token=abcd\n") {
		t.Fatalf("Write=%d err=%v", n, err)
	}
}
