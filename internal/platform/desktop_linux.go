//go:build linux

package platform

// Linux 桌面集成：开机自启（~/.config/autostart）与 echomusic:// URL scheme 注册。
// 对照上游 b46fd2f services/platform/StartupIntegration.cpp 与
// ApplicationUrlHandler（scheme 由 desktop 文件声明）。诚实边界：
//   - 自启动写标准 XDG autostart .desktop；不调用 systemd/gsettings。
//   - scheme 注册写用户级 .desktop 并尽力调用 xdg-mime；无 xdg-mime 时只落文件，
//     由桌面环境按 MimeType 识别。

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	appDesktopName = "echo-music-go.desktop"
	appDisplayName = "echo-music-go"
	urlScheme      = "echomusic"
)

func escapeExec(executable string) string {
	escaped := executable
	escaped = strings.ReplaceAll(escaped, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	escaped = strings.ReplaceAll(escaped, "`", "\\`")
	escaped = strings.ReplaceAll(escaped, "$", `\$`)
	escaped = strings.ReplaceAll(escaped, "%", "%%")
	escaped = strings.ReplaceAll(escaped, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, "\n", `\n`)
	escaped = strings.ReplaceAll(escaped, "\r", `\r`)
	escaped = strings.ReplaceAll(escaped, "\t", `\t`)
	return escaped
}

// desktopEntry 生成自启动 .desktop（带 --autostart 标记）。executable 为空、
// 含 '=' 或 NUL 时返回空串（不可注册）。
func desktopEntry(executable string) string {
	if executable == "" || strings.ContainsRune(executable, '=') || strings.ContainsRune(executable, 0) {
		return ""
	}
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=" + appDisplayName + "\n" +
		"Exec=\"" + escapeExec(executable) + "\" --autostart\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
}

// schemeDesktopEntry 生成 x-scheme-handler 的 .desktop（Exec 带 %u）。
func schemeDesktopEntry(executable string) string {
	if executable == "" || strings.ContainsRune(executable, '=') || strings.ContainsRune(executable, 0) {
		return ""
	}
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=" + appDisplayName + "\n" +
		"Exec=\"" + escapeExec(executable) + "\" %u\n" +
		"MimeType=x-scheme-handler/" + urlScheme + ";\n" +
		"NoDisplay=true\n" +
		"Terminal=false\n"
}

func configHome() (string, error) {
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config"), nil
}

func dataHome() (string, error) {
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}

// AutostartPath 返回自启动 .desktop 的路径。
func AutostartPath() (string, error) {
	cfg, err := configHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "autostart", appDesktopName), nil
}

// AutostartEnabled 报告自启动项是否存在。
func AutostartEnabled() bool {
	path, err := AutostartPath()
	if err != nil {
		return false
	}
	_, statErr := os.Stat(path)
	return statErr == nil
}

// SetAutostart 开/关开机自启。executable 为当前可执行文件路径。
func SetAutostart(enabled bool, executable string) error {
	path, err := AutostartPath()
	if err != nil {
		return err
	}
	if !enabled {
		if _, statErr := os.Stat(path); statErr == nil {
			return os.Remove(path)
		}
		return nil
	}
	entry := desktopEntry(executable)
	if entry == "" {
		return errors.New("platform: 应用路径无法注册为系统自启动项")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, []byte(entry), 0o600)
}

// SchemeDesktopPath 返回 scheme 处理器 .desktop 的路径。
func SchemeDesktopPath() (string, error) {
	dir, err := dataHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "applications", appDesktopName), nil
}

// RegisterURLScheme 写用户级 scheme 处理器 .desktop 并尽力用 xdg-mime 设为默认。
// 即使 xdg-mime 不可用也不报错（桌面环境可按 MimeType 识别）。
func RegisterURLScheme(executable string) error {
	entry := schemeDesktopEntry(executable)
	if entry == "" {
		return errors.New("platform: 应用路径无法注册 URL scheme")
	}
	path, err := SchemeDesktopPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(path, []byte(entry), 0o600); err != nil {
		return err
	}
	if _, lookErr := exec.LookPath("xdg-mime"); lookErr == nil {
		cmd := exec.Command("xdg-mime", "default", filepath.Base(path), "x-scheme-handler/"+urlScheme)
		_ = cmd.Run() // best-effort；失败不影响文件已落盘
	}
	return nil
}

// HasAutostartFlag 报告命令行是否带 --autostart（自启动 .desktop 写入的标记）。
// 主程序据此在托盘建好后隐藏主窗，实现「开机后台启动」。
func HasAutostartFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--autostart" {
			return true
		}
	}
	return false
}

// ExtractOpenURL 从命令行参数里挑出 echomusic:// 链接（scheme 处理器以 %u 传入）。
func ExtractOpenURL(args []string) string {
	for _, arg := range args {
		if strings.HasPrefix(arg, urlScheme+"://") {
			if len(arg) <= 8192 {
				return arg
			}
			return ""
		}
	}
	return ""
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		return err
	}
	return os.Rename(name, path)
}
