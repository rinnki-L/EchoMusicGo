package apiutil

import "testing"

// TestHostOverride 验证 Endpoint.Host 非空时覆盖 Origin 映射的 host
// （对齐上游 client.request(host=...) 直接指定目标 host）。
func TestHostOverride(t *testing.T) {
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	id := Identity{MID: "00000000000000000000000000000000", DFID: "0"}

	// 不设 Host：用 Origin 映射的 gateway host。
	req1, aerr := c.AssembleRequest(id, Endpoint{
		Origin: OriginGateway, Path: "/x", Method: "GET",
	})
	if aerr != nil {
		t.Fatal(aerr)
	}
	if req1.Host != "https://gateway.kugou.com" {
		t.Fatalf("默认 host 不符: %q", req1.Host)
	}

	// 设 Host：覆盖 Origin 映射。
	req2, aerr := c.AssembleRequest(id, Endpoint{
		Origin: OriginGateway, Path: "/x", Method: "GET",
		Host: "https://login.user.kugou.com",
	})
	if aerr != nil {
		t.Fatal(aerr)
	}
	if req2.Host != "https://login.user.kugou.com" {
		t.Fatalf("Host 覆盖未生效: %q", req2.Host)
	}
}

// TestRouterIsNotHost 验证 Router 只写 x-router 头，不改 host。
func TestRouterIsNotHost(t *testing.T) {
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	id := Identity{MID: "00000000000000000000000000000000", DFID: "0"}
	req, aerr := c.AssembleRequest(id, Endpoint{
		Origin: OriginGateway, Path: "/x", Method: "GET",
		Router: "trackercdngz.kugou.com",
	})
	if aerr != nil {
		t.Fatal(aerr)
	}
	if req.Host != "https://gateway.kugou.com" {
		t.Fatalf("Router 不应改 host: %q", req.Host)
	}
	if got := req.Headers.Get("x-router"); got != "trackercdngz.kugou.com" {
		t.Fatalf("x-router 头不符: %q", got)
	}
}
