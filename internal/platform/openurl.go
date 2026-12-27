package platform

// 系统浏览器打开本机回环验证页。只接受 http://127.0.0.1:<port>/verification#<cap>
// 这一种地址，避免把任意 URL / scheme 交给系统打开器；URL 含一次性 capability，
// 调用方不得写日志。

import (
	"errors"
	"net/url"
	"os/exec"
	"runtime"
)

// OpenVerificationURL 用系统默认浏览器打开本机验证页。
func OpenVerificationURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return errors.New("platform: 验证页面地址无效")
	}
	if parsed.Scheme != "http" || parsed.Hostname() != "127.0.0.1" ||
		parsed.Port() == "" || parsed.Path != "/verification" || parsed.Fragment == "" {
		return errors.New("platform: 只允许打开本机验证页面")
	}
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("open", raw)
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", raw)
	default:
		command = exec.Command("xdg-open", raw)
	}
	if err := command.Start(); err != nil {
		return err
	}
	// 不等待浏览器退出；回收子进程避免僵尸。
	go func() { _ = command.Wait() }()
	return nil
}
