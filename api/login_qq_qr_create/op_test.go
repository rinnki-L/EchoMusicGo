package login_qq_qr_create

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"probe/apiutil"
)

func TestHash33(t *testing.T) {
	// utf16("abc")=[97,98,99]：((97*33+98)*33+99)=108966。
	if got := Hash33("abc"); got != 108966 {
		t.Fatalf("Hash33(abc)=%d want 108966", got)
	}
}

func TestCookiesRoundTrip(t *testing.T) {
	h := http.Header{}
	h.Add("Set-Cookie", "pt_login_sig=abc; Path=/; HttpOnly")
	h.Add("Set-Cookie", "qrsig=xyz")
	jar := map[string]string{}
	if apiErr := ParseCookies(h, jar); apiErr != nil {
		t.Fatal(apiErr)
	}
	if jar["pt_login_sig"] != "abc" || jar["qrsig"] != "xyz" {
		t.Fatalf("jar=%v", jar)
	}
	if CookieString(jar) != "pt_login_sig=abc; qrsig=xyz" {
		t.Fatalf("cookie string=%q", CookieString(jar))
	}
}

func TestXLoginDecodeAndValidation(t *testing.T) {
	html := []byte(`<html>src = "https:\x2f\x2fxui.ptlogin2.qq.com\x2fcgi-bin\x2fxlogin?a=1"</html>`)
	u, apiErr := xlogin(html)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if u.String() != "https://xui.ptlogin2.qq.com/cgi-bin/xlogin?a=1" {
		t.Fatalf("url=%q", u.String())
	}
	if _, apiErr := xlogin([]byte(`<html>src = "https://evil.example/cgi-bin/xlogin"</html>`)); apiErr == nil {
		t.Fatal("非法 host 应 decode")
	}
}

type fakeProvider struct {
	responses []*apiutil.ProviderResponse
	errs      []error
	calls     int
}

func (f *fakeProvider) ProviderRequest(_ context.Context, _, _ string, _ map[string]string) (*apiutil.ProviderResponse, error) {
	i := f.calls
	f.calls++
	if i >= len(f.responses) {
		return nil, errors.New("unexpected extra provider call")
	}
	var err error
	if i < len(f.errs) {
		err = f.errs[i]
	}
	return f.responses[i], err
}

func TestExecuteCreatesQR(t *testing.T) {
	png := append([]byte(pngSignature), 1, 2, 3, 4)
	h2 := http.Header{}
	h2.Add("Set-Cookie", "pt_login_sig=sig-1; Path=/")
	h3 := http.Header{}
	h3.Add("Set-Cookie", "qrsig=qr-1; Path=/")
	f := &fakeProvider{responses: []*apiutil.ProviderResponse{
		{Bytes: []byte(`src = "https:\x2f\x2fxui.ptlogin2.qq.com\x2fcgi-bin\x2fxlogin?a=1"`)},
		{Bytes: []byte(""), Headers: h2},
		{Bytes: png, Headers: h3},
	}}
	created, err := Execute(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	if created.Session.PtLoginSig != "sig-1" || created.Session.Qrsig != "qr-1" {
		t.Fatalf("session=%+v", created.Session)
	}
	if created.Session.PtqrToken != Hash33("qr-1") {
		t.Fatalf("ptqrtoken=%d", created.Session.PtqrToken)
	}
	if created.Session.Cookie != "pt_login_sig=sig-1; qrsig=qr-1" {
		t.Fatalf("cookie=%q", created.Session.Cookie)
	}
	if created.Session.OpenloginData != "a=1" {
		t.Fatalf("openlogin_data=%q", created.Session.OpenloginData)
	}
	if !strings.HasPrefix(created.ImageDataURL, "data:image/png;base64,") {
		t.Fatalf("image data url 前缀不符: %q", created.ImageDataURL)
	}
}
