//go:build !linux

package platform

// 非 Linux 平台的开机自启 / URL scheme 暂时诚实降级：不注册、不写入系统。
// Windows（注册表 Run + 协议注册）、macOS（登录项 + CFBundleURLTypes）需另写实现。

import "errors"

var errUnsupported = errors.New("platform: 当前平台未实现开机自启/URL scheme 注册")

// AutostartPath 在非 Linux 平台返回错误。
func AutostartPath() (string, error) { return "", errUnsupported }

// AutostartEnabled 在非 Linux 平台恒为 false。
func AutostartEnabled() bool { return false }

// SetAutostart 在非 Linux 平台返回未实现错误。
func SetAutostart(enabled bool, executable string) error { return errUnsupported }

// SchemeDesktopPath 在非 Linux 平台返回错误。
func SchemeDesktopPath() (string, error) { return "", errUnsupported }

// RegisterURLScheme 在非 Linux 平台返回未实现错误。
func RegisterURLScheme(executable string) error { return errUnsupported }

// HasAutostartFlag 报告命令行是否带 --autostart。非 Linux 暂无自启动注册，
// 但参数识别保持跨平台一致，不把该标记当未知参数。
func HasAutostartFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--autostart" {
			return true
		}
	}
	return false
}

// ExtractOpenURL 仍可用于识别参数里的 echomusic:// 链接。
func ExtractOpenURL(args []string) string {
	for _, arg := range args {
		if hasSchemePrefix(arg) && len(arg) <= 8192 {
			return arg
		}
	}
	return ""
}

func hasSchemePrefix(s string) bool {
	const prefix = "echomusic://"
	if len(s) < len(prefix) {
		return false
	}
	return s[:len(prefix)] == prefix
}
