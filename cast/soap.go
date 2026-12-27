package cast

// SOAP action 构造、发送与响应解析，对齐 echo-upnp lib.rs 的 action：对指定
// 服务执行 SOAP action，返回输出参数。所有网络动作带超时；响应体受 4 MiB 上限。
//
// SOAPACTION 头 = "<serviceType>#<action>"；请求体是
// <s:Envelope><s:Body><u:Action xmlns:u=serviceType>参数…</u:Action></s:Body></s:Envelope>。

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	// soapTimeout 是单次 action 的超时（与描述抓取一致的 8s）。
	soapTimeout = 8 * time.Second
	soapNS      = "http://schemas.xmlsoap.org/soap/envelope/"
	soapEnc     = "http://schemas.xmlsoap.org/soap/encoding/"
)

// Arg 是一个有序的 SOAP 入参。顺序有时影响设备解析，故用切片而非 map。
type Arg struct {
	Name  string
	Value string
}

// defaultHTTPClient 是不设整体超时的客户端：单个请求的超时由各自的 ctx 控制，
// 流式音频（relay）需要长期存活。
func defaultHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 nil,
			MaxIdleConns:          8,
			IdleConnTimeout:       30 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
	}
}

// soapBody 捕获 SOAP Body 下任意子节点，用于泛型解析响应。
type soapBody struct {
	XMLName xml.Name
	Nodes   []soapNode `xml:",any"`
}

type soapNode struct {
	XMLName  xml.Name
	Text     string     `xml:",chardata"`
	Children []soapNode `xml:",any"`
}

type soapEnvelope struct {
	Body soapBody `xml:"Body"`
}

// buildSOAP 生成 action 请求体。
func buildSOAP(serviceType, action string, args []Arg) []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>`)
	b.WriteString(`<s:Envelope xmlns:s="` + soapNS + `" s:encodingStyle="` + soapEnc + `"><s:Body>`)
	b.WriteString(`<u:` + action + ` xmlns:u="` + serviceType + `">`)
	for _, a := range args {
		b.WriteString("<" + a.Name + ">")
		xml.EscapeText(&b, []byte(a.Value))
		b.WriteString("</" + a.Name + ">")
	}
	b.WriteString(`</u:` + action + `></s:Body></s:Envelope>`)
	return b.Bytes()
}

// parseSOAP 从响应体提取第一个响应元素的子参数（名→文本）。SOAP Fault 会转成
// 错误（只保留 faultstring 的简要文本）。
func parseSOAP(body []byte) (map[string]string, error) {
	var env soapEnvelope
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("%w: 响应 XML 无效", ErrActionFailed)
	}
	if len(env.Body.Nodes) == 0 {
		return nil, fmt.Errorf("%w: 响应为空", ErrActionFailed)
	}
	resp := env.Body.Nodes[0]
	if resp.XMLName.Local == "Fault" {
		msg := faultString(resp)
		if msg == "" {
			msg = "設備返回错误"
		}
		return nil, fmt.Errorf("%w: %s", ErrActionFailed, msg)
	}
	out := make(map[string]string, len(resp.Children))
	for _, c := range resp.Children {
		out[c.XMLName.Local] = c.Text
	}
	return out, nil
}

// faultString digs the faultstring out of a Fault node.
func faultString(n soapNode) string {
	for _, c := range n.Children {
		if c.XMLName.Local == "faultstring" {
			return trimSpace(c.Text)
		}
		if s := faultString(c); s != "" {
			return s
		}
	}
	return ""
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\n' || s[start] == '\r' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\n' || s[end-1] == '\r' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}

// Action runs one SOAP action against svc and returns its output parameters.
func (d *Device) Action(ctx context.Context, svc *Service, action string, args []Arg) (map[string]string, error) {
	if d == nil || svc == nil || svc.ControlURL == "" {
		return nil, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, soapTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, svc.ControlURL, bytes.NewReader(buildSOAP(svc.ServiceType, action, args)))
	if err != nil {
		return nil, ErrActionFailed
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+svc.ServiceType+"#"+action+`"`)

	client := d.client
	if client == nil {
		client = defaultHTTPClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrActionFailed, "请求发送失败")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDescriptionBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: 读取响应失败", ErrActionFailed)
	}
	if len(body) > maxDescriptionBytes {
		return nil, fmt.Errorf("%w: 响应过大", ErrActionFailed)
	}
	// A SOAP Fault may come back with HTTP 500; parse the body regardless so the
	// faultstring survives, but surface non-2xx that carried no usable body.
	out, perr := parseSOAP(body)
	if perr != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("%w: HTTP %d", ErrActionFailed, resp.StatusCode)
		}
		return nil, perr
	}
	return out, nil
}
