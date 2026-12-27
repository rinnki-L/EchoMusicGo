package airplay

// RTSP/1.0 请求序列化与响应解析。RAOP 使用纯文本 RTSP（未加密控制通道），
// 请求含 CSeq、Content-Length 和若干 Apple 头；响应按 CRLF 分帧，body 长度由
// Content-Length 决定。解析上限防止恶意设备耗尽内存。

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

const (
	maxRTSPHeaderBytes = 64 << 10
	maxRTSPBodyBytes   = 4 << 20
)

type rtspRequest struct {
	method  string
	uri     string
	headers map[string]string
	body    []byte
}

func newRTSPRequest(method, uri string) *rtspRequest {
	return &rtspRequest{method: method, uri: uri, headers: make(map[string]string)}
}

func (r *rtspRequest) header(key, value string) *rtspRequest {
	r.headers[key] = value
	return r
}

func (r *rtspRequest) clone() *rtspRequest {
	c := &rtspRequest{method: r.method, uri: r.uri, body: append([]byte(nil), r.body...), headers: make(map[string]string, len(r.headers))}
	for k, v := range r.headers {
		c.headers[k] = v
	}
	return c
}

func (r *rtspRequest) serialize(cseq uint32) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s RTSP/1.0\r\n", r.method, r.uri)
	fmt.Fprintf(&b, "CSeq: %d\r\n", cseq)
	if len(r.body) > 0 {
		fmt.Fprintf(&b, "Content-Length: %d\r\n", len(r.body))
	}
	keys := make([]string, 0, len(r.headers))
	for k := range r.headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s: %s\r\n", k, r.headers[k])
	}
	b.WriteString("\r\n")
	out := []byte(b.String())
	return append(out, r.body...)
}

type rtspResponse struct {
	status  int
	text    string
	headers map[string]string
	body    []byte
}

func (r *rtspResponse) header(name string) string {
	return r.headers[strings.ToLower(name)]
}

func readRTSPResponse(br *bufio.Reader) (*rtspResponse, error) {
	line, err := readRTSPLine(br, maxRTSPHeaderBytes)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(line, " ", 3)
	if len(parts) < 2 || !strings.HasPrefix(parts[0], "RTSP/") {
		return nil, fmt.Errorf("airplay: 非 RTSP 响应")
	}
	code, err := strconv.Atoi(parts[1])
	if err != nil || code < 100 || code > 999 {
		return nil, fmt.Errorf("airplay: 无效 RTSP 状态码")
	}
	resp := &rtspResponse{status: code, headers: make(map[string]string)}
	if len(parts) == 3 {
		resp.text = parts[2]
	}
	total := len(line)
	for {
		line, err = readRTSPLine(br, maxRTSPHeaderBytes-total)
		if err != nil {
			return nil, err
		}
		total += len(line) + 2
		if line == "" {
			break
		}
		if i := strings.IndexByte(line, ':'); i > 0 {
			resp.headers[strings.ToLower(strings.TrimSpace(line[:i]))] = strings.TrimSpace(line[i+1:])
		}
	}
	n := 0
	if v := resp.header("content-length"); v != "" {
		n, err = strconv.Atoi(v)
		if err != nil || n < 0 || n > maxRTSPBodyBytes {
			return nil, fmt.Errorf("airplay: 无效 Content-Length")
		}
	}
	if n > 0 {
		resp.body = make([]byte, n)
		if _, err := io.ReadFull(br, resp.body); err != nil {
			return nil, fmt.Errorf("airplay: RTSP body 截断")
		}
	}
	return resp, nil
}

func readRTSPLine(br *bufio.Reader, remaining int) (string, error) {
	if remaining <= 0 {
		return "", errors.New("airplay: RTSP 头过大")
	}
	line, err := br.ReadString('\n')
	if err != nil {
		return "", err
	}
	if len(line) > remaining {
		return "", errors.New("airplay: RTSP 头过大")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// digestAuthorization computes RFC 2617 MD5 digest for RAOP password
// receivers. Returns "" when the challenge lacks realm/nonce.
func digestAuthorization(username, pass, method, uri, challenge string) string {
	realm := quotedDigestField(challenge, "realm")
	nonce := quotedDigestField(challenge, "nonce")
	if realm == "" || nonce == "" {
		return ""
	}
	h := func(s string) string {
		sum := md5.Sum([]byte(s))
		return hex.EncodeToString(sum[:])
	}
	ha1 := h(username + ":" + realm + ":" + pass)
	ha2 := h(method + ":" + uri)
	response := h(ha1 + ":" + nonce + ":" + ha2)
	return fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s"`,
		username, realm, nonce, uri, response)
}

func quotedDigestField(header, field string) string {
	lower := strings.ToLower(header)
	needle := strings.ToLower(field) + "=\""
	i := strings.Index(lower, needle)
	if i < 0 {
		return ""
	}
	start := i + len(needle)
	rest := header[start:]
	if j := strings.IndexByte(rest, '"'); j >= 0 {
		return rest[:j]
	}
	return ""
}

// parseTransportHeader extracts the receiver's ports from a RAOP SETUP response.
func parseTransportHeader(header string) (RaopPorts, error) {
	var p RaopPorts
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		switch {
		case strings.HasPrefix(part, "server_port="):
			p.ServerPort = atoiPort(strings.TrimPrefix(part, "server_port="))
		case strings.HasPrefix(part, "control_port="):
			p.ControlPort = atoiPort(strings.TrimPrefix(part, "control_port="))
		case strings.HasPrefix(part, "timing_port="):
			p.TimingPort = atoiPort(strings.TrimPrefix(part, "timing_port="))
		}
	}
	if p.ServerPort == 0 {
		return p, errors.New("airplay: SETUP 未返回 server_port")
	}
	return p, nil
}

func atoiPort(s string) uint16 {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 || n > 65535 {
		return 0
	}
	return uint16(n)
}
