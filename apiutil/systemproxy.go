package apiutil

// 系统代理读取：对齐上游 b46fd2f services/network/LinuxSystemProxy（libproxy）
// 的目标——按系统配置给请求挑代理。诚实降级：本实现不链接 libproxy，只读
// 环境变量（HTTPS_PROXY/HTTP_PROXY 等）与 Linux 的 GNOME gsettings manual 配置；
// 读不到就直连，不猜测、不经由不可信代理。

import (
	"context"
	"net"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const gsettingsTimeout = 1500 * time.Millisecond

// gsettingsGet 是 gsettings 读取的可注入实现（测试替换）。
var gsettingsGet = func(schema, key string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), gsettingsTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gsettings", "get", schema, key).Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// ReadSystemProxy 返回可用的代理 URL（含 scheme://host:port）。优先环境变量，
// 其次 Linux GNOME gsettings；都没有返回 ok=false。
func ReadSystemProxy() (string, bool) {
	for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			continue
		}
		if u, err := url.Parse(v); err == nil && u.Scheme != "" && u.Host != "" {
			return v, true
		}
	}
	if runtime.GOOS == "linux" {
		return linuxSystemProxy()
	}
	return "", false
}

// linuxSystemProxy 读 GNOME proxy 配置（mode=manual 时取 https/http 的 host+port）。
func linuxSystemProxy() (string, bool) {
	mode, ok := gsettingsGet("org.gnome.system.proxy", "mode")
	if !ok {
		return "", false
	}
	if strings.Trim(mode, "'\"") != "manual" {
		return "", false
	}
	for _, name := range []string{"https", "http"} {
		schema := "org.gnome.system.proxy." + name
		host, ok := gsettingsGet(schema, "host")
		if !ok {
			continue
		}
		host = strings.Trim(host, "'\"")
		port, ok := gsettingsGet(schema, "port")
		if !ok {
			continue
		}
		port = strings.Trim(port, "'\"")
		if host == "" || port == "" || port == "0" {
			continue
		}
		return "http://" + net.JoinHostPort(host, port), true
	}
	return "", false
}
