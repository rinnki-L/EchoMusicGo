package platform

import (
	"runtime"
	"strings"
	"testing"
)

func TestOpenVerificationURLRejectsNonLoopbackPage(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"空地址", ""},
		{"非 http", "https://127.0.0.1:1234/verification#cap"},
		{"非本机", "http://192.168.1.10:1234/verification#cap"},
		{"缺端口", "http://127.0.0.1/verification#cap"},
		{"错误路径", "http://127.0.0.1:1234/other#cap"},
		{"缺 capability", "http://127.0.0.1:1234/verification"},
		{"非法 URL", "://127.0.0.1:1234/verification#cap"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := OpenVerificationURL(c.raw); err == nil {
				t.Fatalf("OpenVerificationURL(%q) accepted", c.raw)
			}
		})
	}
}

// TestOpenVerificationURLCommandFailure 用一个合法回环地址走到命令启动分支；
// 清空 PATH 让系统打开器不可用，测试只验证失败被如实返回，不会真的拉起浏览器。
func TestOpenVerificationURLCommandFailure(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skipf("unsupported GOOS %s", runtime.GOOS)
	}
	t.Setenv("PATH", "")
	err := OpenVerificationURL("http://127.0.0.1:38080/verification#capability")
	if err == nil {
		t.Fatal("OpenVerificationURL succeeded without a browser command")
	}
	if strings.Contains(err.Error(), "capability") {
		t.Fatalf("error leaks capability: %v", err)
	}
}
