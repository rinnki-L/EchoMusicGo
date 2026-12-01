// Package login_wx_create 对应上游 module/login_wx_create.rs：微信二维码创建。
// token → SDK ticket → 签名 qrconnect。真实登录需微信 App 扫码，本机无法端到端验证。
package login_wx_create

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"probe/api"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLoginWxCreate,
		SnakeName:  "login_wx_create",
		Upstream:   "module/login_wx_create.rs",
		OriginHint: "api.weixin.qq.com / open.weixin.qq.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "login_wx_create 传输客户端不支持 provider 请求")
			}
			return Execute(ctx, client)
		},
	})
}

// Query 无入参。
type Query struct{}

// Client 需要 provider 直连。
type Client interface {
	ProviderRequest(ctx context.Context, method, rawURL string, headers map[string]string) (*apiutil.ProviderResponse, error)
}

var _ Client = (*apiutil.Client)(nil)

type wireToken struct {
	AccessToken string `json:"access_token"`
}

type wireTicket struct {
	Errcode int64   `json:"errcode"`
	Ticket  *string `json:"ticket"`
}

type wireQR struct {
	Errcode int64   `json:"errcode"`
	UUID    *string `json:"uuid"`
	QRCode  *struct {
		QrcodeBase64 string `json:"qrcodebase64"`
	} `json:"qrcode"`
}

// Execute 对齐 login_wx_create.rs:36-115。
func Execute(ctx context.Context, client Client) (*Session, error) {
	tokenURL := providerURL("https://api.weixin.qq.com/cgi-bin/token", [][2]string{
		{"appid", loginkit.WXLiteAppID},
		{"secret", loginkit.WXLiteSecret},
		{"grant_type", "client_credential"},
	})
	tresp, reqErr := client.ProviderRequest(ctx, http.MethodGet, tokenURL, nil)
	if reqErr != nil {
		return nil, reqErr
	}
	var token wireToken
	if err := jsonutil.Decode(tresp.Bytes, &token); err != nil {
		return nil, apierr.Decode()
	}

	ticketURL := providerURL("https://api.weixin.qq.com/cgi-bin/ticket/getticket", [][2]string{
		{"access_token", token.AccessToken},
		{"type", "2"},
	})
	tkresp, reqErr := client.ProviderRequest(ctx, http.MethodGet, ticketURL, nil)
	if reqErr != nil {
		return nil, reqErr
	}
	var ticket wireTicket
	if err := jsonutil.Decode(tkresp.Bytes, &ticket); err != nil {
		return nil, apierr.Decode()
	}
	if ticket.Errcode != 0 {
		return nil, apierr.Business(ticket.Errcode)
	}
	if ticket.Ticket == nil || *ticket.Ticket == "" {
		return nil, apierr.Decode()
	}

	timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	nonce := fmt.Sprintf("%x", md5.Sum(randomBytes()))
	signature := fmt.Sprintf("%x", sha1.Sum([]byte(
		"appid="+loginkit.WXLiteAppID+"&noncestr="+nonce+"&sdk_ticket="+*ticket.Ticket+"&timestamp="+timestamp)))
	qrURL := providerURL("https://open.weixin.qq.com/connect/sdk/qrconnect", [][2]string{
		{"appid", loginkit.WXLiteAppID},
		{"noncestr", nonce},
		{"timestamp", timestamp},
		{"scope", "snsapi_userinfo"},
		{"signature", signature},
	})
	qresp, reqErr := client.ProviderRequest(ctx, http.MethodGet, qrURL, nil)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(qresp.Bytes)
}

// Convert 对齐 login_wx_create.rs:116-134。
func Convert(raw []byte) (*Session, error) {
	var wire wireQR
	if err := jsonutil.Decode(raw, &wire); err != nil {
		return nil, apierr.Decode()
	}
	if wire.Errcode != 0 {
		return nil, apierr.Business(wire.Errcode)
	}
	if wire.UUID == nil || *wire.UUID == "" {
		return nil, apierr.Decode()
	}
	if wire.QRCode == nil {
		return nil, apierr.Decode()
	}
	return &Session{
		Key:          *wire.UUID,
		ImageDataURL: "data:image/jpeg;base64," + wire.QRCode.QrcodeBase64,
	}, nil
}

func randomBytes() []byte {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return buf[:]
}

func providerURL(base string, pairs [][2]string) string {
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, url.QueryEscape(p[0])+"="+url.QueryEscape(p[1]))
	}
	return base + "?" + strings.Join(parts, "&")
}
