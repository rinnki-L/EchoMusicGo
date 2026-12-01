// Package diag 是分发版基建：非阻塞结构化日志、本地崩溃记录、诊断包导出。
//
// 三条纪律（与 apierr / AGENTS.md 一致）：
//  1. 任何写盘或导出内容都不得携带 URL、签名 query、token、授权头、凭证文件原文；
//  2. 生产者在热路径上只做一次非阻塞入队，不落盘、不回调 UI、不等待；
//  3. 不照搬上游 Qt 架构——这里只用 Go 标准库 + goroutine + zip。
//
// 上游语义参照（只读副本 470c938）：crates/echo-log/src/lib.rs:10-28,109-136
// 的有界队列 + try_lock + 丢弃计数 + 单消费者批量 drain；
// services/logging/DiagnosticService.cpp:128-363 的诊断包内容与逐行脱敏。
package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const appDirName = "echo-music-go"

// 测试可覆盖根目录；生产恒为空，走用户配置目录。
var baseDirOverride string

var (
	urlPattern         = regexp.MustCompile(`https?://[^\s"'<>]+`)
	querySecretPattern = regexp.MustCompile(
		`(?i)([?&](?:token|signature|sign|key|auth|authorization|secret|passwd|pwd)=)[^&\s]+`)
	secretKVPattern = regexp.MustCompile(
		`(?i)\b(token|authorization|signature|sign|secret|passwd|pwd|cookie|api[_-]?key|access[_-]?key)\b\s*[=:]\s*("[^"]*"|'[^']*'|[^\s,;&]+)`)
)

// BaseDir 返回应用数据根目录（$XDG_CONFIG_HOME/echo-music-go），目录权限 0700。
func BaseDir() (string, error) {
	if baseDirOverride != "" {
		return baseDirOverride, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("diag: 无法确定配置目录: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

func ensureDir(dir string) error {
	return os.MkdirAll(dir, 0o700)
}

// LogDir / CrashDir 返回日志与崩溃记录目录（必要时创建）。
func LogDir() (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "logs")
	return dir, ensureDir(dir)
}

func CrashDir() (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "crashes")
	return dir, ensureDir(dir)
}

func DefaultLogPath() (string, error) {
	dir, err := LogDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "app.log"), nil
}

// Redact 把日志/导出文本中的地址、凭证与超长内容换成占位符。
// 宁可多脱敏一点，也不能把签名 query 或 token 写进可分发材料。
func Redact(s string) string {
	if s == "" {
		return ""
	}
	s = urlPattern.ReplaceAllString(s, "[url]")
	s = querySecretPattern.ReplaceAllString(s, "$1[redacted]")
	s = secretKVPattern.ReplaceAllString(s, "$1=[redacted]")
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		s = strings.ReplaceAll(s, home, "<home>")
	}
	const maxBytes = 8192
	if len(s) > maxBytes {
		s = s[:maxBytes] + "…[truncated]"
	}
	return s
}

// safeTarget 只保留 ASCII 字母数字与 . _ -，长度上限 80（对齐 echo-log）。
func safeTarget(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() >= 80 {
			break
		}
	}
	return b.String()
}

// Platform 返回 "os/arch"，供崩溃记录与诊断包使用。
func Platform() string { return runtime.GOOS + "/" + runtime.GOARCH }
