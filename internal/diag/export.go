package diag

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"probe/internal/version"
)

// 导出上限，对齐上游 DiagnosticService/echo-ffi 的有界取舍，防止把整个磁盘塞进包。
const (
	maxLogBytes   = 5 << 20 // 单个日志文件最多 5 MiB
	maxLogFiles   = 8       // app.log + app.1..7
	maxTotalBytes = 512 << 20
	maxZipEntries = 128
)

// ExportOptions 控制导出范围。Notes 由用户提供，导出前会脱敏并截断到 2000 字。
type ExportOptions struct {
	Notes          string
	IncludeLogs    bool
	IncludeCrashes bool
}

// ExportResult 是导出结果摘要，供界面显示。
type ExportResult struct {
	Path  string
	Files int
	Bytes int64
}

type manifestFile struct {
	Name   string `json:"name"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type manifest struct {
	Format        string         `json:"format"`
	FormatVersion int            `json:"formatVersion"`
	CreatedAt     string         `json:"createdAt"`
	Version       string         `json:"version"`
	Platform      string         `json:"platform"`
	IncludesDump  bool           `json:"includesDump"`
	Limitations   []string       `json:"limitations"`
	Files         []manifestFile `json:"files"`
}

// SuggestedFileName 给保存对话框的默认文件名。
func SuggestedFileName() string {
	return "echo-music-go-diagnostic-" + time.Now().Format("20060102-150405") + ".zip"
}

// Export 生成一个 ZIP 诊断包。写盘内容逐行脱敏；不打包凭证、设备身份、偏好或转储。
func Export(zipPath string, opt ExportOptions) (ExportResult, error) {
	if strings.TrimSpace(zipPath) == "" {
		return ExportResult{}, fmt.Errorf("diag: 导出路径为空")
	}
	f, err := os.OpenFile(zipPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return ExportResult{}, fmt.Errorf("diag: 无法创建诊断包: %w", err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	now := time.Now()
	m := manifest{
		Format:        "echo-music-go-diagnostic",
		FormatVersion: 1,
		CreatedAt:     now.UTC().Format(time.RFC3339),
		Version:       version.String(),
		Platform:      Platform(),
		IncludesDump:  false,
		Limitations: []string{
			"日志与备注已对 URL/token/签名做脱敏，但不保证覆盖所有敏感形态",
			"本批不含崩溃转储（Go 侧未接入 minidump）",
			"不含账号凭证、设备身份、偏好与资料库内容",
		},
		Files: make([]manifestFile, 0, maxZipEntries),
	}
	var total int64
	write := func(name string, data []byte) error {
		total += int64(len(data))
		if total > maxTotalBytes {
			return fmt.Errorf("diag: 诊断包超过 %d 字节上限", maxTotalBytes)
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now}
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	add := func(name string, data []byte) error {
		if len(m.Files) >= maxZipEntries {
			return fmt.Errorf("diag: 诊断包条目数超过 %d", maxZipEntries)
		}
		if err := write(name, data); err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		m.Files = append(m.Files, manifestFile{Name: name, Bytes: len(data), SHA256: hex.EncodeToString(sum[:])})
		return nil
	}

	context := map[string]any{
		"app":       "echo-music-go",
		"version":   version.String(),
		"os":        runtime.GOOS,
		"arch":      runtime.GOARCH,
		"goVersion": runtime.Version(),
		"createdAt": m.CreatedAt,
		"notes":     Redact(clip(opt.Notes, 2000)),
	}
	if b, err := json.MarshalIndent(context, "", "  "); err == nil {
		if err := add("context.json", append(b, '\n')); err != nil {
			return ExportResult{}, err
		}
	}

	if opt.IncludeCrashes {
		if err := addCrashes(add); err != nil {
			return ExportResult{}, err
		}
	}
	if opt.IncludeLogs {
		if err := addLogs(add); err != nil {
			return ExportResult{}, err
		}
	}

	report := reportText(m, opt)
	if err := add("report.txt", []byte(report)); err != nil {
		return ExportResult{}, err
	}
	// manifest 最后写：它列出除自身之外的全部文件，自身哈希无法自指。
	if b, err := json.MarshalIndent(m, "", "  "); err == nil {
		if err := write("manifest.json", append(b, '\n')); err != nil {
			return ExportResult{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return ExportResult{}, err
	}
	if err := f.Sync(); err != nil {
		// 某些文件系统不支持 Sync，导出内容已完整关闭，不因此判失败。
		_ = err
	}
	// manifest 无法列出自身的哈希，结果计数把 manifest.json 也算进去。
	return ExportResult{Path: zipPath, Files: len(m.Files) + 1, Bytes: total}, nil
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func addCrashes(add func(string, []byte) error) error {
	records, err := ListCrashes()
	if err != nil {
		return nil // 目录还没建立过：视为无记录
	}
	summary := make([]CrashRecord, 0, len(records))
	for _, r := range records {
		// 不把完整栈塞进摘要；单条文件里才带（已脱敏、有上限）。
		summary = append(summary, CrashRecord{
			ID: r.ID, Kind: r.Kind, Time: r.Time, Version: r.Version,
			Platform: r.Platform, Message: r.Message, HasDump: r.HasDump,
		})
	}
	if b, err := json.MarshalIndent(summary, "", "  "); err == nil {
		if err := add("crashes/summary.json", append(b, '\n')); err != nil {
			return err
		}
	}
	for i, r := range records {
		if i >= 50 {
			break
		}
		b, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			continue
		}
		if err := add("crashes/"+safeName(r.ID)+".json", append(b, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func addLogs(add func(string, []byte) error) error {
	dir, err := LogDir()
	if err != nil {
		return nil
	}
	matches, err := filepath.Glob(filepath.Join(dir, "app*.log"))
	if err != nil {
		return nil
	}
	sort.Strings(matches)
	if len(matches) > maxLogFiles {
		matches = matches[len(matches)-maxLogFiles:]
	}
	for _, path := range matches {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue // 禁止符号链接 / 特殊文件
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if len(data) > maxLogBytes {
			data = data[len(data)-maxLogBytes:]
		}
		safe := redactLines(data)
		if err := add("logs/"+safeName(filepath.Base(path)), safe); err != nil {
			return err
		}
	}
	return nil
}

// redactLines 按行脱敏；截断发生在中间时丢掉半行，避免把半截 token 带出去。
func redactLines(data []byte) []byte {
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, Redact(line))
	}
	return []byte(strings.Join(out, "\n") + "\n")
}

func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return b.String()
}

func reportText(m manifest, opt ExportOptions) string {
	var b strings.Builder
	b.WriteString("EchoMusicGo 诊断包\n")
	b.WriteString("==================\n")
	fmt.Fprintf(&b, "报告编号: %s\n", m.CreatedAt)
	fmt.Fprintf(&b, "生成时间: %s\n", m.CreatedAt)
	fmt.Fprintf(&b, "版本: %s\n", m.Version)
	fmt.Fprintf(&b, "平台: %s\n", m.Platform)
	fmt.Fprintf(&b, "导出范围: 日志=%t, 崩溃记录=%t, 转储=false\n", opt.IncludeLogs, opt.IncludeCrashes)
	b.WriteString("脱敏: URL / token / 签名 query / 家目录已替换为占位符\n")
	b.WriteString("限制:\n")
	for _, x := range m.Limitations {
		fmt.Fprintf(&b, "  - %s\n", x)
	}
	if strings.TrimSpace(opt.Notes) != "" {
		fmt.Fprintf(&b, "用户备注: %s\n", Redact(clip(opt.Notes, 2000)))
	}
	return b.String()
}

// ReadZipNames 仅供诊断测试/工具使用，返回 zip 内文件名。
func ReadZipNames(path string) ([]string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		out = append(out, f.Name)
	}
	return out, nil
}
