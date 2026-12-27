package services

import (
	"context"
	"errors"
	"testing"

	"probe/apiutil"
)

type fakeFormClient struct {
	raw []byte
	err error
	eps []apiutil.Endpoint
	ids []apiutil.Identity
}

func (f *fakeFormClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	f.ids = append(f.ids, id)
	return f.raw, f.err
}

func (f *fakeFormClient) ProviderRequest(context.Context, string, string, map[string]string) (*apiutil.ProviderResponse, error) {
	return nil, errors.New("no provider expected")
}

func TestPasswordLoginSavesCredentialsAndAccount(t *testing.T) {
	st := openStore(t)
	lib := openLibrary(t)
	c := &fakeFormClient{raw: []byte(`{"status":1,"error_code":0,"data":{"userid":7,"token":"tok","t1":"refresh","nickname":"昵称","pic":"http://a"}}`)}
	s := NewLoginMethods(st, c)
	if err := s.SetAccounts(lib); err != nil {
		t.Fatal(err)
	}
	auth, err := s.PasswordLogin(context.Background(), "user", "password")
	if err != nil {
		t.Fatal(err)
	}
	if auth.UserID != 7 || auth.Token != "tok" {
		t.Fatalf("授权不符: %+v", auth)
	}
	creds, found, err := LoadCredentials(st)
	if err != nil || !found || creds.UserID != 7 || creds.Token != "tok" || creds.RefreshCredential != "refresh" {
		t.Fatalf("凭证未保存: %+v found=%v err=%v", creds, found, err)
	}
	accounts, err := lib.Accounts()
	if err != nil || len(accounts) != 1 || accounts[0].UserID != 7 || !accounts[0].Active {
		t.Fatalf("账号未登记: %+v err=%v", accounts, err)
	}
	if len(c.eps) != 1 || c.eps[0].Path != "/v9/login_by_pwd" {
		t.Fatalf("请求路径不符: %+v", c.eps)
	}
}

func TestPasswordLoginPropagatesError(t *testing.T) {
	st := openStore(t)
	c := &fakeFormClient{raw: []byte(`{"status":0,"error_code":34173,"message":"密码错误"}`)}
	if _, err := NewLoginMethods(st, c).PasswordLogin(context.Background(), "user", "p"); err == nil {
		t.Fatal("期望错误")
	}
	if _, found, _ := LoadCredentials(st); found {
		t.Fatal("失败不应写凭证")
	}
}

func TestSendSMSCode(t *testing.T) {
	st := openStore(t)
	c := &fakeFormClient{raw: []byte(`{"status":1,"error_code":0}`)}
	if err := NewLoginMethods(st, c).SendSMSCode(context.Background(), "13800138000"); err != nil {
		t.Fatal(err)
	}
	if len(c.eps) != 1 || c.eps[0].Path != "/v7/send_mobile_code" {
		t.Fatalf("请求路径不符: %+v", c.eps)
	}
	if c.ids[0].DFID != "-" {
		t.Fatalf("发码应使用 DFID=-: %+v", c.ids[0])
	}
}

func TestSMSLoginSelectionThenAccount(t *testing.T) {
	st := openStore(t)
	c := &fakeFormClient{raw: []byte(`{"status":0,"error_code":34175,"data":{"info_list":[{"userid":11,"nickname":"小明","username":"ming"}]}}`)}
	s := NewLoginMethods(st, c)
	out, err := s.SMSLogin(context.Background(), "13800138000", "123456", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Authorization != nil || len(out.Candidates) != 1 || out.Candidates[0].UserID != 11 {
		t.Fatalf("候选结果不符: %+v", out)
	}
	// 选定账号后再提交一次：带 userid，成功落盘。
	userID := uint64(11)
	c.raw = []byte(`{"status":1,"error_code":0,"data":{"userid":11,"token":"tok","t1":"refresh","nickname":"小明"}}`)
	out, err = s.SMSLogin(context.Background(), "13800138000", "123456", &userID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Authorization == nil || out.Authorization.UserID != 11 {
		t.Fatalf("授权结果不符: %+v", out)
	}
	creds, found, err := LoadCredentials(st)
	if err != nil || !found || creds.UserID != 11 || creds.Token != "tok" {
		t.Fatalf("凭证未保存: %+v found=%v err=%v", creds, found, err)
	}
}

func TestVerificationInfo(t *testing.T) {
	st := openStore(t)
	c := &fakeFormClient{raw: []byte(`{"status":1,"error_code":0,"data":{"v_type":32,"v_type_list":[32],"url":"KGCodeTX|x"}}`)}
	got, err := NewLoginMethods(st, c).VerificationInfo(context.Background(), "event-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "sms" || got.Vendor != "TX" {
		t.Fatalf("配置不符: %+v", got)
	}
	if len(c.eps) != 1 || c.eps[0].Path != "/verifyservice/v3/get_verify_info" {
		t.Fatalf("请求路径不符: %+v", c.eps)
	}
}

// TestVerificationInfoUsesDeviceOnlyIdentity 登录挑战配置必须与匿名登录请求
// 同源：本机存着旧账号 token 时，get_verify_info 也不能带 userid/token。
func TestVerificationInfoUsesDeviceOnlyIdentity(t *testing.T) {
	st := loginStore(t)
	c := &fakeFormClient{raw: []byte(`{"status":1,"error_code":0,"data":{"v_type":23,"v_type_list":[23],"url":"KGCodeTX|x"}}`)}
	if _, err := NewLoginMethods(st, c).VerificationInfo(context.Background(), "event-2"); err != nil {
		t.Fatal(err)
	}
	if len(c.ids) != 1 {
		t.Fatalf("请求身份数=%d", len(c.ids))
	}
	if c.ids[0].UserID != 0 || c.ids[0].Token != "" || c.ids[0].T1 != "" {
		t.Fatalf("验证配置不应带旧账号身份: %+v", c.ids[0])
	}
	if c.ids[0].MID == "" || c.ids[0].DFID == "" {
		t.Fatalf("设备快照缺失: %+v", c.ids[0])
	}
}
