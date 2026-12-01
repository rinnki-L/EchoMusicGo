package diag

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"probe/internal/version"
)

// CrashRecord 是本地崩溃记录摘要。字段白名单刻意保守：不写命令行、环境变量、
// 绝对路径或 dump（对齐只读副本 DiagnosticRecords.cpp:66-83 的取舍）。
type CrashRecord struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Time     string `json:"time"`
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Message  string `json:"message"`
	Stack    string `json:"stack,omitempty"`
	HasDump  bool   `json:"hasDump"`
}

// KindText 给界面显示用的中文类型名。
func (r CrashRecord) KindText() string {
	switch r.Kind {
	case "panic":
		return "程序崩溃"
	case "signal":
		return "致命信号"
	case "error":
		return "致命错误"
	default:
		return "异常退出-原因未知"
	}
}

// TimeText 返回本地化的 "2006-01-02 15:04:05"；坏值原样返回。
func (r CrashRecord) TimeText() string {
	t, err := time.Parse(time.RFC3339, r.Time)
	if err != nil {
		return r.Time
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func newID(now time.Time) string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return now.UTC().Format("20060102T150405.000000000")
	}
	return now.UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b[:])
}

// RecordCrash 写一条崩溃记录（0600），返回落盘后的摘要。stack 会截断到 64 KiB
// 并整体脱敏；不携带 dump —— 本批不引入原生崩溃转储（见导出限制）。
func RecordCrash(kind, message, stack string) (CrashRecord, error) {
	dir, err := CrashDir()
	if err != nil {
		return CrashRecord{}, err
	}
	now := time.Now()
	if len(stack) > 64*1024 {
		stack = stack[:64*1024] + "\n…[truncated]"
	}
	r := CrashRecord{
		ID:       newID(now),
		Kind:     kind,
		Time:     now.UTC().Format(time.RFC3339),
		Version:  version.String(),
		Platform: Platform(),
		Message:  Redact(message),
		Stack:    Redact(stack),
		HasDump:  false,
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return CrashRecord{}, err
	}
	path := filepath.Join(dir, r.ID+".json")
	if err := os.WriteFile(path, append(b, '\n'), 0o600); err != nil {
		return CrashRecord{}, fmt.Errorf("diag: 写崩溃记录失败: %w", err)
	}
	return r, nil
}

// ListCrashes 读取本地记录，按时间倒序、最多 50 条。
func ListCrashes() ([]CrashRecord, error) {
	dir, err := CrashDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]CrashRecord, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var r CrashRecord
		if json.Unmarshal(b, &r) != nil || r.ID == "" {
			continue
		}
		// 再次脱敏：兼容早期版本写下的记录。
		r.Message = Redact(r.Message)
		r.Stack = Redact(r.Stack)
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	if len(out) > 50 {
		out = out[:50]
	}
	return out, nil
}

// RecoverFrame 在 UI 帧回调 defer 调用：记录 panic 与栈、排空日志，然后原样
// 重新 panic（不吞掉崩溃，也不假装正常）。main goroutine 的 panic 不在本批
// 覆盖范围内——那需要 main.go 加 defer，见交付说明。
func RecoverFrame() {
	if r := recover(); r != nil {
		rec, err := RecordCrash("panic", fmt.Sprint(r), string(debug.Stack()))
		if err == nil {
			Default().Log(Error, "diag", "UI 帧 panic 已记录: "+rec.ID)
		}
		Default().Close()
		panic(r)
	}
}
