// Package login_qq_qr_check 对应上游 module/login_qq_qr_check.rs：QQ 二维码轮询。
// 回调 ptuiCB(...) 只当数据解析（绝不 eval）；授权阶段跟随受限重定向取 openid/access_token。
// 真实登录需 QQ App 扫码确认，本机无法端到端验证。
package login_qq_qr_check

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"

	"probe/api"
	"probe/api/login_qq_qr_create"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLoginQqQrCheck,
		SnakeName:  "login_qq_qr_check",
		Upstream:   "module/login_qq_qr_check.rs",
		OriginHint: "xui.ptlogin2.qq.com /ssl/ptqrlogin",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login_qq_qr_check 查询类型不匹配")
			}
			client, ok2 := c.(Client)
			if !ok2 {
				return nil, apierr.New(apierr.KindInternal, "login_qq_qr_check 传输客户端不支持 provider 请求")
			}
			return Execute(ctx, client, *query)
		},
	})
}

// Query 对齐 login_qq_qr_check.rs:10-13（deny_unknown_fields）。
type Query struct {
	Session login_qq_qr_create.Session
}

// Result 对齐 login_qq_qr_check.rs 的输出：state + 可选 authorization。
type Result struct {
	State         string                  `json:"state"`
	Authorization *loginkit.Authorization `json:"authorization,omitempty"`
}

// Client 需要 provider 直连。
type Client interface {
	ProviderRequest(ctx context.Context, method, rawURL string, headers map[string]string) (*apiutil.ProviderResponse, error)
}

var _ Client = (*apiutil.Client)(nil)

const qqUserAgent = "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36"

// Execute 对齐 login_qq_qr_check.rs:219-260。
func Execute(ctx context.Context, client Client, q Query) (*Result, error) {
	s := q.Session
	if s.Qrsig == "" || s.PtLoginSig == "" || s.Cookie == "" || s.OpenloginData == "" || len(s.Cookie) > 32768 {
		return nil, apierr.New(apierr.KindInput, "QQ二维码会话无效")
	}
	token := strconv.FormatUint(uint64(s.PtqrToken), 10)
	nonce := "0." + strconv.FormatUint(uint64(timeNonce()), 10)
	rawURL := providerURL("https://xui.ptlogin2.qq.com/ssl/ptqrlogin", [][2]string{
		{"u1", "http://connect.qq.com"},
		{"from_ui", "1"},
		{"type", "1"},
		{"ptlang", "2052"},
		{"ptqrtoken", token},
		{"daid", "381"},
		{"aid", "716027609"},
		{"pt_3rd_aid", loginkit.QQLiteAppID},
		{"pt_openlogin_data", s.OpenloginData},
		{"device", "2"},
		{"ptopt", "1"},
		{"pt_uistyle", "35"},
		{"jsver", "v1.36.0"},
		{"login_sig", s.PtLoginSig},
		{"r", nonce},
	})
	headers := map[string]string{"User-Agent": qqUserAgent, "Referer": s.XLoginURL, "Cookie": s.Cookie}
	resp, reqErr := client.ProviderRequest(ctx, http.MethodGet, rawURL, headers)
	if reqErr != nil {
		return nil, reqErr
	}
	state, apiErr := convert(resp.Bytes)
	if apiErr != nil {
		return nil, apiErr
	}
	if state != "provider_authorized" {
		return &Result{State: state}, nil
	}
	fields, apiErr := callback(resp.Bytes)
	if apiErr != nil {
		return nil, apiErr
	}
	if len(fields) < 3 || fields[2] == "" {
		return nil, apierr.New(apierr.KindProvider, "QQ授权未返回跳转地址")
	}
	auth, apiErr := authorize(ctx, client, s, fields[2], resp.Headers)
	if apiErr != nil {
		return nil, apiErr
	}
	return &Result{State: state, Authorization: auth}, nil
}

// convert 对齐 login_qq_qr_check.rs:170-180。
func convert(bytes []byte) (string, *apierr.ApiError) {
	fields, apiErr := callback(bytes)
	if apiErr != nil {
		return "", apiErr
	}
	switch fields[0] {
	case "66":
		return "waiting", nil
	case "65":
		return "expired", nil
	case "67":
		return "scanned", nil
	case "0":
		return "provider_authorized", nil
	default:
		return "", apierr.New(apierr.KindProvider, "QQ扫码失败，请重新获取二维码")
	}
}

// callback 对齐 login_qq_qr_check.rs:15-118：只解析 ptuiCB(...) 的字符串文法。
func callback(bytes []byte) ([]string, *apierr.ApiError) {
	text := strings.TrimSpace(string(bytes))
	inner := strings.TrimSuffix(text, ";")
	inner = strings.TrimPrefix(inner, "ptuiCB(")
	if !strings.HasSuffix(inner, ")") {
		return nil, apierr.Decode()
	}
	inner = inner[:len(inner)-1]
	runes := []rune(inner)
	i := 0
	var fields []string
	for i < len(runes) {
		for i < len(runes) && isSpace(runes[i]) {
			i++
		}
		if i >= len(runes) || runes[i] != '\'' {
			return nil, apierr.Decode()
		}
		i++
		var units []uint16
		for {
			if i >= len(runes) {
				return nil, apierr.Decode()
			}
			c := runes[i]
			i++
			if c == '\'' {
				break
			}
			if c == '\\' {
				if i >= len(runes) {
					return nil, apierr.Decode()
				}
				esc := runes[i]
				i++
				switch esc {
				case 'x', 'u':
					count := 2
					if esc == 'u' {
						count = 4
					}
					var unit uint16
					for k := 0; k < count; k++ {
						if i >= len(runes) {
							return nil, apierr.Decode()
						}
						d := hexDigit(runes[i])
						i++
						if d < 0 {
							return nil, apierr.Decode()
						}
						unit = unit<<4 | uint16(d)
					}
					units = append(units, unit)
				case '\\', '\'', '"':
					units = append(units, uint16(esc))
				case 'n':
					units = append(units, 10)
				case 'r':
					units = append(units, 13)
				case 't':
					units = append(units, 9)
				case 'b':
					units = append(units, 8)
				case 'f':
					units = append(units, 12)
				default:
					return nil, apierr.Decode()
				}
			} else {
				if c == '\n' || c == '\r' {
					return nil, apierr.Decode()
				}
				units = append(units, utf16.Encode([]rune{c})...)
			}
		}
		fields = append(fields, string(utf16.Decode(units)))
		for i < len(runes) && isSpace(runes[i]) {
			i++
		}
		if i >= len(runes) {
			break
		}
		if runes[i] != ',' {
			return nil, apierr.Decode()
		}
		i++
		if i >= len(runes) {
			return nil, apierr.Decode()
		}
	}
	if len(fields) == 0 {
		return nil, apierr.Decode()
	}
	return fields, nil
}

// credentialsURL 对齐 login_qq_qr_check.rs:182-201：只提取数据，不导航/执行 provider URL。
func credentialsURL(rawURL string) (*loginkit.Authorization, *apierr.ApiError) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, apierr.Decode()
	}
	pairs := map[string]string{}
	for k, v := range parsed.Query() {
		if len(v) > 0 {
			pairs[k] = v[0]
		}
	}
	if parsed.Fragment != "" {
		if frag, err := url.Parse("https://callback.invalid/?" + parsed.Fragment); err == nil {
			for k, v := range frag.Query() {
				if _, exists := pairs[k]; !exists && len(v) > 0 {
					pairs[k] = v[0]
				}
			}
		}
	}
	id, token := pairs["openid"], pairs["access_token"]
	if id != "" && token != "" {
		return &loginkit.Authorization{OpenID: id, AccessToken: token}, nil
	}
	return nil, nil
}

// htmlValue 对齐 login_qq_qr_check.rs:202-211。
func htmlValue(text, key string) (string, bool) {
	idx := strings.Index(text, key)
	if idx < 0 {
		return "", false
	}
	tail := strings.TrimLeft(text[idx+len(key):], "\"' :=")
	end := strings.IndexAny(tail, "&\"' \n\r\t")
	value := tail
	if end >= 0 {
		value = tail[:end]
	}
	if value == "" || len(value) > 16384 {
		return "", false
	}
	return value, true
}

var allowedAuthorizeHosts = map[string]struct{}{
	"xui.ptlogin2.qq.com": {},
	"ssl.ptlogin2.qq.com": {},
	"ptlogin2.qq.com":     {},
	"ui.ptlogin2.qq.com":  {},
	"graph.qq.com":        {},
	"connect.qq.com":      {},
	"openmobile.qq.com":   {},
}

// authorize 对齐 login_qq_qr_check.rs:212-281：跟随受限重定向，从 URL/HTML 取凭证。
func authorize(ctx context.Context, client Client, s login_qq_qr_create.Session, initial string, pollHeaders http.Header) (*loginkit.Authorization, *apierr.ApiError) {
	jar := map[string]string{}
	for _, pair := range strings.Split(s.Cookie, ";") {
		if k, v, ok := strings.Cut(strings.TrimSpace(pair), "="); ok {
			jar[k] = v
		}
	}
	if apiErr := login_qq_qr_create.ParseCookies(pollHeaders, jar); apiErr != nil {
		return nil, apiErr
	}

	target := initial
	if !strings.HasPrefix(target, "http") && !strings.HasPrefix(target, "auth:") {
		target = "https://" + target
	}
	cur, err := url.Parse(target)
	if err != nil {
		return nil, apierr.Decode()
	}
	for n := 0; n < 10; n++ {
		if auth, apiErr := credentialsURL(cur.String()); apiErr != nil {
			return nil, apiErr
		} else if auth != nil {
			return auth, nil
		}
		if _, ok := allowedAuthorizeHosts[cur.Hostname()]; !ok {
			return nil, apierr.New(apierr.KindProvider, "QQ授权地址无效")
		}
		headers := map[string]string{
			"User-Agent":      qqUserAgent,
			"Referer":         s.XLoginURL,
			"Cookie":          login_qq_qr_create.CookieString(jar),
			"Accept":          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
			"Accept-Language": "zh-CN,zh;q=0.9",
		}
		resp, reqErr := client.ProviderRequest(ctx, http.MethodGet, cur.String(), headers)
		if reqErr != nil {
			return nil, asApiError(reqErr)
		}
		if apiErr := login_qq_qr_create.ParseCookies(resp.Headers, jar); apiErr != nil {
			return nil, apiErr
		}
		if loc := resp.Headers.Get("Location"); loc != "" {
			next, err := cur.Parse(loc)
			if err != nil {
				return nil, apierr.Decode()
			}
			cur = next
			continue
		}
		text := string(resp.Bytes)
		openid, ok1 := htmlValue(text, "openid")
		token, ok2 := htmlValue(text, "access_token")
		if ok1 && ok2 {
			return &loginkit.Authorization{OpenID: openid, AccessToken: token}, nil
		}
		break
	}
	return nil, apierr.New(apierr.KindProvider, "QQ授权凭证获取失败，请重新扫码")
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r'
}

func hexDigit(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r >= 'a' && r <= 'f':
		return int(r-'a') + 10
	case r >= 'A' && r <= 'F':
		return int(r-'A') + 10
	}
	return -1
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}

// providerURL 按给定顺序拼 query。
func providerURL(base string, pairs [][2]string) string {
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, url.QueryEscape(p[0])+"="+url.QueryEscape(p[1]))
	}
	return base + "?" + strings.Join(parts, "&")
}

// timeNonce 生成随机 uint64（对齐上游 "0.{随机 uint64}" 的 nonce）。
func timeNonce() uint64 {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return binary.BigEndian.Uint64(buf[:])
}
