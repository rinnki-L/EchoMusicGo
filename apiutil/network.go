package apiutil

// 网络增强的可选开关（设置项）：DoH 解析与系统代理读取。二者默认关闭，行为与
// 之前完全一致；开启后经 resetTransport 重建 Transport。见 doh.go / systemproxy.go。

import "strings"

// SetDoH 开/关 DoH 解析。开启用当前端点（空则默认 Cloudflare DoH）。成功返回
// true；传输重建失败会回滚到关闭。
func (c *Client) SetDoH(enabled bool) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dohEnabled = enabled
	if enabled {
		endpoint := c.dohEndpoint
		if endpoint == "" {
			endpoint = defaultDoHEndpoint
		}
		c.dohResolver = newDoHResolver(endpoint)
	} else {
		c.dohResolver = nil
	}
	if err := c.resetTransport(); err != nil {
		c.dohEnabled = false
		c.dohResolver = nil
		_ = c.resetTransport()
		return false
	}
	return true
}

// SetDoHEndpoint 设置 DoH 端点（https）。空串表示用默认端点。非法端点返回 false。
func (c *Client) SetDoHEndpoint(endpoint string) bool {
	if c == nil {
		return false
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint != "" && !validDoHEndpoint(endpoint) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dohEndpoint = endpoint
	if c.dohEnabled {
		c.dohResolver = newDoHResolver(endpoint)
		if err := c.resetTransport(); err != nil {
			return false
		}
	}
	return true
}

// DoHEnabled 报告 DoH 是否启用。
func (c *Client) DoHEnabled() bool {
	if c == nil {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.dohEnabled
}

// SetSystemProxy 开/关系统代理读取。
func (c *Client) SetSystemProxy(enabled bool) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.systemProxy = enabled
	if err := c.resetTransport(); err != nil {
		c.systemProxy = false
		_ = c.resetTransport()
		return false
	}
	return true
}

// SystemProxyEnabled 报告是否启用系统代理读取。
func (c *Client) SystemProxyEnabled() bool {
	if c == nil {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.systemProxy
}
