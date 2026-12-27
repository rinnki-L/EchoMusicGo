package services

// 验证码确认编排测试：指纹生成、提交语义、失败透传。

import (
	"context"
	"encoding/base64"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

// TestVerificationFingerprintFromStore 用落盘设备快照生成 SID/EDT：
// sid 是 RSA-2048 OAEP 密文，edt 是 AES 分组密文（apiutil/fingerprint.go）。
func TestVerificationFingerprintFromStore(t *testing.T) {
	st := openStore(t)
	svc := NewVerification(st, &fakeClient{})
	fp, err := svc.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	rawSID, err := base64.StdEncoding.DecodeString(fp.SID)
	if err != nil || len(rawSID) != 256 {
		t.Fatalf("sid 形态不符: len=%d err=%v", len(rawSID), err)
	}
	rawEDT, err := base64.StdEncoding.DecodeString(fp.EDT)
	if err != nil || len(rawEDT) == 0 || len(rawEDT)%16 != 0 {
		t.Fatalf("edt 形态不符: len=%d err=%v", len(rawEDT), err)
	}
}

// TestVerificationSubmitMapsSuccess 断言提交走 /v4/verify_user_info 且返回确认。
func TestVerificationSubmitMapsSuccess(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0}`)}}
	ack, err := NewVerification(st, c).Submit(context.Background(), "ev-1", 32, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if ack == nil || !ack.Acknowledged {
		t.Fatalf("ack=%+v", ack)
	}
	if len(c.endpoints) != 1 || c.endpoints[0].Path != "/v4/verify_user_info" ||
		c.endpoints[0].Origin != apiutil.OriginVerification {
		t.Fatalf("endpoint=%+v", c.endpoints)
	}
}

// TestVerificationSubmitPropagatesBusiness 失败原样透出 business 码。
func TestVerificationSubmitPropagatesBusiness(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":0,"error_code":30791}`)}}
	_, err := NewVerification(st, c).Submit(context.Background(), "ev-1", 23, "bad")
	if err == nil {
		t.Fatal("期望 business 失败")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 30791 {
		t.Fatalf("err=%+v", err)
	}
}

// TestVerificationSubmitRejectsInvalidInput 空验证码在 api 层就失败，不发请求。
func TestVerificationSubmitRejectsInvalidInput(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{}
	_, err := NewVerification(st, c).Submit(context.Background(), "ev-1", 32, "  ")
	if err == nil {
		t.Fatal("期望 input 失败")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}

// TestVerificationSubmitSideDT 走 sidedt operation，返回 JSON 字节。
func TestVerificationSubmitSideDT(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0}`)}}
	out, err := NewVerification(st, c).SubmitSideDT(context.Background(), "ev-2", 32, "654321")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"acknowledged":true}` {
		t.Fatalf("返回字节=%q", out)
	}
}

// TestVerificationRequiresStoreAndClient 缺依赖时不 panic，返回固定文案错误。
func TestVerificationRequiresStoreAndClient(t *testing.T) {
	if _, err := NewVerification(nil, &fakeClient{}).Fingerprint(); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := openStore(t)
	if _, err := NewVerification(st, nil).Submit(context.Background(), "e", 32, "1"); err == nil {
		t.Fatal("缺客户端应报错")
	}
}

type identityCaptureClient struct {
	id  apiutil.Identity
	raw []byte
}

func (c *identityCaptureClient) RequestEndpoint(_ context.Context, id apiutil.Identity, _ apiutil.Endpoint) ([]byte, error) {
	c.id = id
	return c.raw, nil
}

// TestSubmitLoginChallengeUsesDeviceOnlyIdentity 登录挑战与 login.Execute 一样
// 只用设备快照：即使本机存着旧账号凭证，userid/token 也不能带进验证提交。
func TestSubmitLoginChallengeUsesDeviceOnlyIdentity(t *testing.T) {
	st := loginStore(t) // 含 userid=900001 / token=TOK
	c := &identityCaptureClient{raw: []byte(`{"status":1,"error_code":0}`)}
	if err := NewVerification(st, c).SubmitLoginChallenge(context.Background(), "ev-3", 32, "123456"); err != nil {
		t.Fatal(err)
	}
	if c.id.UserID != 0 || c.id.Token != "" || c.id.T1 != "" {
		t.Fatalf("验证提交不应带旧账号身份: %+v", c.id)
	}
	if c.id.MID == "" || c.id.DFID == "" {
		t.Fatalf("设备快照缺失: %+v", c.id)
	}
}
