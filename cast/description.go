package cast

// 设备描述（UPnP Device Description）抓取与解析，对齐 echo-upnp lib.rs 的
// load_device：从受控的 SSDP Location 拉取 XML，解析顶层/嵌套设备的服务端点，
// 并把 controlURL/eventSubURL/SCPDURL 解析成绝对 URL。
//
// 安全：只接受 http/https、无 userinfo、host 非空；响应体上限 4 MiB；网络动作
// 带超时，避免死设备悬挂会话。

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// maxDescriptionBytes 是设备描述/SCPD 的响应体上限（echo-upnp 4 MiB 补丁）。
	maxDescriptionBytes = 4 << 20
	// descriptionTimeout 是单次描述抓取的整体超时。
	descriptionTimeout = 8 * time.Second
	// maxServices 是一次快照里保留的服务数上限（echo-upnp MAX_SERVICES_IN_SNAPSHOT）。
	maxServices = 64
)

// Service is one UPnP service endpoint with absolute URLs resolved against the
// device base URL.
type Service struct {
	ServiceType string
	ServiceID   string
	ControlURL  string
	EventSubURL string
	SCPDURL     string
}

// Device is a parsed UPnP MediaRenderer description. It is the handle the
// session uses to send SOAP actions.
type Device struct {
	DescriptionURL string
	FriendlyName   string
	Manufacturer   string
	ModelName      string
	UDN            string
	DeviceType     string
	services       []Service
	client         *http.Client
}

type serviceNode struct {
	ServiceType string `xml:"serviceType"`
	ServiceID   string `xml:"serviceId"`
	ControlURL  string `xml:"controlURL"`
	EventSubURL string `xml:"eventSubURL"`
	SCPDURL     string `xml:"SCPDURL"`
}

type deviceNode struct {
	DeviceType   string        `xml:"deviceType"`
	FriendlyName string        `xml:"friendlyName"`
	Manufacturer string        `xml:"manufacturer"`
	ModelName    string        `xml:"modelName"`
	UDN          string        `xml:"UDN"`
	Services     []serviceNode `xml:"serviceList>service"`
	Devices      []deviceNode  `xml:"deviceList>device"`
}

type rootDoc struct {
	URLBase string     `xml:"URLBase"`
	Device  deviceNode `xml:"device"`
}

// validateDeviceURL enforces the description-URL policy: scheme ∈ {http,https},
// non-empty host, no userinfo. Kept as a pure string scan like echo-upnp so it is
// independent of net/url's cross-version quirks.
func validateDeviceURL(raw string) error {
	off := strings.Index(raw, "://")
	if off < 0 {
		return ErrBadURL
	}
	scheme := strings.ToLower(raw[:off])
	if scheme != "http" && scheme != "https" {
		return ErrBadURL
	}
	authority := raw[off+3:]
	if i := strings.IndexAny(authority, "/?#"); i >= 0 {
		authority = authority[:i]
	}
	if authority == "" {
		return ErrBadURL
	}
	if strings.Contains(authority, "@") {
		return ErrBadURL
	}
	// host must not be empty even with a port (":8080").
	host := authority
	if i := strings.LastIndex(host, ":"); i >= 0 && !strings.Contains(host[i:], "]") {
		host = host[:i]
	}
	if host == "" {
		return ErrBadURL
	}
	return nil
}

// LoadDevice fetches and parses the device description at descriptionURL.
func LoadDevice(ctx context.Context, descriptionURL string) (*Device, error) {
	return loadDeviceWithClient(ctx, descriptionURL, defaultHTTPClient())
}

func loadDeviceWithClient(ctx context.Context, descriptionURL string, client *http.Client) (*Device, error) {
	if err := validateDeviceURL(descriptionURL); err != nil {
		return nil, err
	}
	base, err := url.Parse(descriptionURL)
	if err != nil {
		return nil, ErrBadURL
	}
	ctx, cancel := context.WithTimeout(ctx, descriptionTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, descriptionURL, nil)
	if err != nil {
		return nil, ErrBadURL
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, ErrNoDescription
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: HTTP %d", ErrNoDescription, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDescriptionBytes+1))
	if err != nil {
		return nil, ErrNoDescription
	}
	if len(body) > maxDescriptionBytes {
		return nil, fmt.Errorf("%w: 描述过大", ErrNoDescription)
	}
	doc, err := parseDescription(body)
	if err != nil {
		return nil, err
	}
	return buildDevice(descriptionURL, base, doc), nil
}

// parseDescription unmarshals the root device document.
func parseDescription(body []byte) (rootDoc, error) {
	var doc rootDoc
	if err := xml.Unmarshal(body, &doc); err != nil {
		return rootDoc{}, fmt.Errorf("%w: 描述 XML 无效", ErrNoDescription)
	}
	if doc.Device.DeviceType == "" && doc.Device.UDN == "" && len(doc.Device.Services) == 0 {
		return rootDoc{}, fmt.Errorf("%w: 描述缺少 device 节点", ErrNoDescription)
	}
	return doc, nil
}

// buildDevice resolves service URLs and flattens nested devices into one list.
func buildDevice(descriptionURL string, base *url.URL, doc rootDoc) *Device {
	resolveBase := base
	if strings.TrimSpace(doc.URLBase) != "" {
		if ub, err := url.Parse(strings.TrimSpace(doc.URLBase)); err == nil && ub.IsAbs() {
			resolveBase = ub
		}
	}
	d := &Device{
		DescriptionURL: descriptionURL,
		FriendlyName:   strings.TrimSpace(doc.Device.FriendlyName),
		Manufacturer:   strings.TrimSpace(doc.Device.Manufacturer),
		ModelName:      strings.TrimSpace(doc.Device.ModelName),
		UDN:            strings.TrimSpace(doc.Device.UDN),
		DeviceType:     strings.TrimSpace(doc.Device.DeviceType),
		client:         defaultHTTPClient(),
	}
	var walk func(node deviceNode)
	walk = func(node deviceNode) {
		// Prefer the MediaRenderer node's friendly name when the root one is blank.
		if d.FriendlyName == "" && strings.TrimSpace(node.FriendlyName) != "" {
			d.FriendlyName = strings.TrimSpace(node.FriendlyName)
		}
		for _, svc := range node.Services {
			if len(d.services) >= maxServices {
				return
			}
			s := Service{
				ServiceType: strings.TrimSpace(svc.ServiceType),
				ServiceID:   strings.TrimSpace(svc.ServiceID),
				ControlURL:  resolveRef(resolveBase, svc.ControlURL),
				EventSubURL: resolveRef(resolveBase, svc.EventSubURL),
				SCPDURL:     resolveRef(resolveBase, svc.SCPDURL),
			}
			d.services = append(d.services, s)
		}
		for _, child := range node.Devices {
			walk(child)
		}
	}
	walk(doc.Device)
	return d
}

// resolveRef resolves ref against base; empty stays empty, absolute passes through.
func resolveRef(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if base == nil {
		return u.String()
	}
	return base.ResolveReference(u).String()
}

// findService returns the first service whose type contains want (e.g.
// "AVTransport"). A single unusable endpoint never hides the others.
func (d *Device) findService(want string) *Service {
	if d == nil {
		return nil
	}
	for i := range d.services {
		s := &d.services[i]
		if strings.Contains(s.ServiceType, ":"+want+":") && s.ControlURL != "" {
			return s
		}
	}
	return nil
}

// AVTransport returns the AVTransport control service, or nil.
func (d *Device) AVTransport() *Service { return d.findService("AVTransport") }

// RenderingControl returns the RenderingControl control service, or nil.
func (d *Device) RenderingControl() *Service { return d.findService("RenderingControl") }

// ConnectionManager returns the ConnectionManager service, or nil.
func (d *Device) ConnectionManager() *Service { return d.findService("ConnectionManager") }
