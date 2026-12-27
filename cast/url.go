package cast

// 描述 URL 的严格校验与规整（SSDP LOCATION → 可用描述地址）。对齐
// SsdpDiscovery::location：只接受 http/https、无 userinfo、无 fragment；
// 0.0.0.0 用发送方地址补全；指向本机 loopback 但来自非本机发送方的拒绝。

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

var errURLRejected = errors.New("cast: URL 被拒绝")

// parseStrictURLFrom validates and normalizes a raw LOCATION URL, returning the
// fully-encoded string. sender is used to fill 0.0.0.0 and to reject loopback.
func parseStrictURLFrom(raw string, sender net.IP) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", errURLRejected
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errURLRejected
	}
	if u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", errURLRejected
	}
	host := u.Hostname()
	switch {
	case host == "0.0.0.0":
		if sender == nil || sender.To4() == nil || sender.IsUnspecified() {
			return "", errURLRejected
		}
		if port := u.Port(); port != "" {
			u.Host = net.JoinHostPort(sender.String(), port)
		} else {
			u.Host = sender.String()
		}
	case isLoopbackHost(host):
		if sender != nil && !sender.IsLoopback() {
			return "", errURLRejected
		}
	}
	return u.String(), nil
}

// isLoopbackHost reports whether host is "localhost" or a loopback IP.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
