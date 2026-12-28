//go:build linux

package platform

import (
	"os"
	"strings"
	"testing"
)

func TestDesktopEntry(t *testing.T) {
	entry := desktopEntry("/opt/echo app/bin")
	if !strings.Contains(entry, `Exec="/opt/echo app/bin" --autostart`) {
		t.Fatalf("自启动 Exec 行不符:\n%s", entry)
	}
	if !strings.Contains(entry, "X-GNOME-Autostart-enabled=true") {
		t.Errorf("缺少 GNOME 自启标记:\n%s", entry)
	}
	// 含 '=' 的路径拒绝注册。
	if desktopEntry("a=b") != "" {
		t.Error("含 '=' 的路径应拒绝")
	}
	if desktopEntry("") != "" {
		t.Error("空路径应拒绝")
	}
}

func TestSchemeDesktopEntry(t *testing.T) {
	entry := schemeDesktopEntry("/opt/app")
	if !strings.Contains(entry, "MimeType=x-scheme-handler/echomusic;") {
		t.Fatalf("缺少 scheme MimeType:\n%s", entry)
	}
	if !strings.Contains(entry, `Exec="/opt/app" %u`) {
		t.Fatalf("scheme Exec 行不符:\n%s", entry)
	}
}

func TestSetAutostartRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if AutostartEnabled() {
		t.Fatal("初始不应启用")
	}
	if err := SetAutostart(true, "/opt/echo"); err != nil {
		t.Fatal(err)
	}
	if !AutostartEnabled() {
		t.Fatal("启用后 AutostartEnabled 应为真")
	}
	path, err := AutostartPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `Exec="/opt/echo" --autostart`) {
		t.Fatalf("自启动文件内容不符:\n%s", data)
	}
	if err := SetAutostart(false, ""); err != nil {
		t.Fatal(err)
	}
	if AutostartEnabled() {
		t.Fatal("关闭后应删除自启动项")
	}
	// 关闭不存在的项仍返回 nil。
	if err := SetAutostart(false, ""); err != nil {
		t.Fatalf("重复关闭应幂等：%v", err)
	}
}

func TestHasAutostartFlag(t *testing.T) {
	if !HasAutostartFlag([]string{"--foo", "--autostart"}) {
		t.Fatal("应识别 --autostart")
	}
	if HasAutostartFlag([]string{"--foo", "autostart"}) {
		t.Fatal("不应把普通参数当自启动标记")
	}
}

func TestExtractOpenURL(t *testing.T) {
	args := []string{"--foo", "echomusic://song/42", "bar"}
	if got := ExtractOpenURL(args); got != "echomusic://song/42" {
		t.Fatalf("ExtractOpenURL=%q", got)
	}
	if got := ExtractOpenURL([]string{"--autostart"}); got != "" {
		t.Fatalf("无链接时应为空，得到 %q", got)
	}
}
