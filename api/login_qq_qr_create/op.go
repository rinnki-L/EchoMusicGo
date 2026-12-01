// Package login_qq_qr_create 对应上游 module/login_qq_qr_create.rs：QQ 二维码创建。
// 解析授权 HTML、xlogin 的 Set-Cookie 与 PNG 二维码；会话材料只交给登录编排层。
// 需 QQ App 扫码，真机无法本地验证。
package login_qq_qr_create

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"probe/api"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLoginQqQrCreate,
		SnakeName:  "login_qq_qr_create",
		Upstream:   "module/login_qq_qr_create.rs",
		OriginHint: "openmobile.qq.com / xui.ptlogin2.qq.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "login_qq_qr_create 传输客户端不支持 provider 请求")
			}
			return Execute(ctx, client)
		},
	})
}

// Query 无入参（对齐 login_qq_qr_create.rs:73 execute(client)）。
type Query struct{}

// Client 需要 provider 直连（*apiutil.Client 天然满足）。
type Client interface {
	ProviderRequest(ctx context.Context, method, rawURL string, headers map[string]string) (*apiutil.ProviderResponse, error)
}

var _ Client = (*apiutil.Client)(nil)

const (
	qqUserAgent  = "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36"
	qqQRLoginURL = "https://xui.ptlogin2.qq.com/"
	qqSignSalt   = "fe4a24d80fcf253a00676a808f62c2c6"
	pngSignature = "\x89PNG\r\n\x1a\n"
)

// Execute 对齐 login_qq_qr_create.rs:73-163。
func Execute(ctx context.Context, client Client) (*Created, error) {
	now := strconv.FormatInt(time.Now().Unix(), 10)
	sign := fmt.Sprintf("%x", md5.Sum([]byte(qqSignSalt+"_"+now)))

	authURL := providerURL("https://openmobile.qq.com/oauth2.0/m_authorize", [][2]string{
		{"cancel_display", "1"},
		{"sdkp", "a"},
		{"display", "mobile"},
		{"format", "json"},
		{"sign", sign},
		{"sdkv", "3.5.11.lite"},
		{"response_type", "token"},
		{"status_os", "11"},
		{"client_id", loginkit.QQLiteAppID},
		{"switch", "1"},
		{"status_version", "30"},
		{"show_download_ui", "true"},
		{"pf", "openmobile_android"},
		{"scope", "all"},
		{"compat_v", "1"},
		{"status_machine", "MEIZU+18+Pro"},
		{"style", "qr"},
		{"time", now},
		{"redirect_uri", "auth://tauth.qq.com/"},
	})
	headers := map[string]string{"User-Agent": qqUserAgent, "Referer": qqQRLoginURL}
	resp, reqErr := client.ProviderRequest(ctx, http.MethodGet, authURL, headers)
	if reqErr != nil {
		return nil, reqErr
	}
	xloginURL, apiErr := xlogin(resp.Bytes)
	if apiErr != nil {
		return nil, apiErr
	}

	xresp, reqErr := client.ProviderRequest(ctx, http.MethodGet, xloginURL.String(), headers)
	if reqErr != nil {
		return nil, reqErr
	}
	jar := map[string]string{}
	if apiErr := ParseCookies(xresp.Headers, jar); apiErr != nil {
		return nil, apiErr
	}
	sig := jar["pt_login_sig"]
	if sig == "" {
		return nil, apierr.Decode()
	}
	cookie := CookieString(jar)

	nonce := randomNonce()
	qrURL := providerURL("https://xui.ptlogin2.qq.com/ssl/ptqrshow", [][2]string{
		{"s", "8"},
		{"e", "0"},
		{"appid", "716027609"},
		{"type", "0"},
		{"t", nonce},
		{"daid", "381"},
		{"pt_3rd_aid", loginkit.QQLiteAppID},
	})
	qrHeaders := map[string]string{"User-Agent": qqUserAgent, "Referer": xloginURL.String(), "Cookie": cookie}
	qresp, reqErr := client.ProviderRequest(ctx, http.MethodGet, qrURL, qrHeaders)
	if reqErr != nil {
		return nil, reqErr
	}
	if apiErr := ParseCookies(qresp.Headers, jar); apiErr != nil {
		return nil, apiErr
	}
	qrsig := jar["qrsig"]
	if qrsig == "" {
		return nil, apierr.Decode()
	}
	if !strings.HasPrefix(string(qresp.Bytes), pngSignature) {
		return nil, apierr.Decode()
	}

	return &Created{
		Session: Session{
			XLoginURL:     xloginURL.String(),
			PtLoginSig:    sig,
			Qrsig:         qrsig,
			Cookie:        CookieString(jar),
			PtqrToken:     Hash33(qrsig),
			OpenloginData: xloginURL.RawQuery,
		},
		ImageDataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(qresp.Bytes),
	}, nil
}

// ParseCookies 对齐 login_qq_qr_create.rs:30-44：收集 Set-Cookie 的 name=value（首个 ; 前）。
func ParseCookies(headers http.Header, jar map[string]string) *apierr.ApiError {
	for _, raw := range headers.Values("Set-Cookie") {
		pair := strings.SplitN(raw, ";", 2)[0]
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			return apierr.Decode()
		}
		if name != "" {
			jar[name] = value
		}
	}
	return nil
}

// CookieString 对齐 login_qq_qr_create.rs:45-50：BTreeMap 顺序（按 key 排序）拼 "k=v; ..."。
func CookieString(jar map[string]string) string {
	keys := make([]string, 0, len(jar))
	for k := range jar {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+jar[k])
	}
	return strings.Join(parts, "; ")
}

// Hash33 对齐 login_qq_qr_create.rs:52-57：UTF-16 code unit 累加 *33 & 0x7fffffff。
func Hash33(value string) uint32 {
	var sum uint32
	for _, unit := range utf16.Encode([]rune(value)) {
		sum = sum*33 + uint32(unit)
	}
	return sum & 0x7fffffff
}

// xlogin 对齐 login_qq_qr_create.rs:58-92：从 HTML 取 src，解 \\xNN，校验 xlogin host/path。
func xlogin(bytes []byte) (*url.URL, *apierr.ApiError) {
	text := string(bytes)
	const marker = `src = "`
	idx := strings.Index(text, marker)
	if idx < 0 {
		return nil, apierr.Decode()
	}
	tail := text[idx+len(marker):]
	end := strings.IndexByte(tail, '"')
	if end < 0 {
		return nil, apierr.Decode()
	}
	src := tail[:end]
	var decoded strings.Builder
	remaining := src
	for {
		h := strings.Index(remaining, `\x`)
		if h < 0 {
			decoded.WriteString(remaining)
			break
		}
		decoded.WriteString(remaining[:h])
		rest := remaining[h+2:]
		if len(rest) < 2 {
			return nil, apierr.Decode()
		}
		b, err := strconv.ParseUint(rest[:2], 16, 8)
		if err != nil || b > 0x7f {
			return nil, apierr.Decode()
		}
		decoded.WriteByte(byte(b))
		remaining = rest[2:]
	}
	parsed, err := url.Parse(decoded.String())
	if err != nil {
		return nil, apierr.Decode()
	}
	if parsed.Scheme != "https" || parsed.Host != "xui.ptlogin2.qq.com" || parsed.Path != "/cgi-bin/xlogin" {
		return nil, apierr.Decode()
	}
	return parsed, nil
}

// randomNonce 对齐 login_qq_qr_create.rs:129-130 的 "0.{随机 uint64}"。
func randomNonce() string {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return "0." + strconv.FormatUint(binary.BigEndian.Uint64(buf[:]), 10)
}

// providerURL 按给定顺序拼 query（保留 provider 参数顺序）。
func providerURL(base string, pairs [][2]string) string {
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, url.QueryEscape(p[0])+"="+url.QueryEscape(p[1]))
	}
	return base + "?" + strings.Join(parts, "&")
}
