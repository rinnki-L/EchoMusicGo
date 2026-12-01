package apiutil

import (
	"context"
	"strings"
	"testing"
)

// TestProviderRejectsUnsafeURLs 钉住 provider 传输的 host/scheme/port/凭证白名单。
func TestProviderRejectsUnsafeURLs(t *testing.T) {
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	cases := []string{
		"https://evil.example/login",
		"http://api.weixin.qq.com/x",
		"https://api.weixin.qq.com:8443/x",
		"https://u:p@api.weixin.qq.com/x",
	}
	for _, raw := range cases {
		_, perr := c.ProviderRequest(context.Background(), "GET", raw, nil)
		if perr == nil {
			t.Fatalf("%s 应被拒绝", raw)
		}
		if !strings.Contains(perr.Error(), "登录服务地址无效") {
			t.Fatalf("%s 错误应固定文案: %v", raw, perr)
		}
	}
}

func TestProviderWhitelistHosts(t *testing.T) {
	for _, host := range []string{
		"openmobile.qq.com", "xui.ptlogin2.qq.com", "api.weixin.qq.com",
		"open.weixin.qq.com", "long.open.weixin.qq.com", "graph.qq.com", "connect.qq.com",
	} {
		if _, ok := providerHosts[host]; !ok {
			t.Fatalf("白名单缺少 %s", host)
		}
	}
}
