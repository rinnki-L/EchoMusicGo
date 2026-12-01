package login_qq_qr_check

import (
	"context"
	"errors"
	"testing"

	"probe/api/login_qq_qr_create"
	"probe/apierr"
	"probe/apiutil"
)

func TestCallbackParsesGrammar(t *testing.T) {
	raw := []byte(`ptuiCB('0','0','auth://tauth.qq.com/#openid=a&access_token=b','0','ok','O\'Connor \uD83D\uDE00');`)
	fields, apiErr := callback(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if fields[2] != "auth://tauth.qq.com/#openid=a&access_token=b" {
		t.Fatalf("redirect=%q", fields[2])
	}
	if fields[5] != "O'Connor 😀" {
		t.Fatalf("name=%q", fields[5])
	}
	for _, bad := range []string{
		`ptuiCB('66','0','','0','unit','',)`,
		`ptuiCB('66';'0','','0','unit','')`,
		`ptuiCB('66','0','','0','unit','');other()`,
	} {
		if _, err := callback([]byte(bad)); err == nil {
			t.Fatalf("%s 应 decode 失败", bad)
		}
	}
}

func TestConvertStateMapping(t *testing.T) {
	cases := map[string]string{"66": "waiting", "65": "expired", "67": "scanned", "0": "provider_authorized"}
	for code, want := range cases {
		got, err := convert([]byte(`ptuiCB('` + code + `','0','','0','unit','');`))
		if err != nil || got != want {
			t.Fatalf("code %s → %q (%v), want %q", code, got, err, want)
		}
	}
	if _, err := convert([]byte(`ptuiCB('99','0','','0','unit','');`)); err == nil || err.Kind != apierr.KindProvider {
		t.Fatalf("未知 code 应 provider: %v", err)
	}
}

func TestCredentialsURL(t *testing.T) {
	auth, apiErr := credentialsURL("auth://tauth.qq.com/#openid=oid&access_token=tok")
	if apiErr != nil || auth == nil || auth.OpenID != "oid" || auth.AccessToken != "tok" {
		t.Fatalf("fragment 提取失败: %+v %v", auth, apiErr)
	}
	if auth, _ := credentialsURL("https://connect.qq.com/cb?openid=&access_token="); auth != nil {
		t.Fatal("空凭证不应返回")
	}
}

func TestHTMLValue(t *testing.T) {
	text := `x openid: oid-1&access_token=at-1 y`
	if v, ok := htmlValue(text, "openid"); !ok || v != "oid-1" {
		t.Fatalf("openid=%q ok=%v", v, ok)
	}
	if v, ok := htmlValue(text, "access_token"); !ok || v != "at-1" {
		t.Fatalf("access_token=%q ok=%v", v, ok)
	}
}

type fakeProvider struct {
	resp  *apiutil.ProviderResponse
	err   error
	calls int
}

func (f *fakeProvider) ProviderRequest(_ context.Context, _, _ string, _ map[string]string) (*apiutil.ProviderResponse, error) {
	f.calls++
	return f.resp, f.err
}

func validSession() login_qq_qr_create.Session {
	return login_qq_qr_create.Session{
		XLoginURL: "https://xui.ptlogin2.qq.com/cgi-bin/xlogin", PtLoginSig: "sig",
		Qrsig: "qr", Cookie: "qrsig=qr", PtqrToken: 123, OpenloginData: "a=1",
	}
}

func TestExecuteWaiting(t *testing.T) {
	f := &fakeProvider{resp: &apiutil.ProviderResponse{Bytes: []byte(`ptuiCB('66','0','','0','unit','');`)}}
	res, err := Execute(context.Background(), f, Query{Session: validSession()})
	if err != nil {
		t.Fatal(err)
	}
	if res.State != "waiting" || res.Authorization != nil {
		t.Fatalf("res=%+v", res)
	}
	if f.calls != 1 {
		t.Fatalf("calls=%d", f.calls)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	f := &fakeProvider{err: errors.New("should not be called")}
	_, err := Execute(context.Background(), f, Query{Session: login_qq_qr_create.Session{}})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("空会话应 input: %v", err)
	}
	if f.calls != 0 {
		t.Fatal("校验失败不应发请求")
	}
}
