package services

import (
	"context"
	"errors"
	"testing"

	"probe/api/login_qq_qr_create"
	"probe/apiutil"
	"probe/domain"
)

type fakeLMClient struct {
	providerResp  *apiutil.ProviderResponse
	providerErr   error
	providerCalls int
}

func (f *fakeLMClient) RequestEndpoint(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return nil, errors.New("no endpoint expected")
}

func (f *fakeLMClient) ProviderRequest(context.Context, string, string, map[string]string) (*apiutil.ProviderResponse, error) {
	f.providerCalls++
	return f.providerResp, f.providerErr
}

func TestLoginMethodsReady(t *testing.T) {
	if _, err := NewLoginMethods(nil, &fakeLMClient{}).QQCreate(context.Background()); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := openStore(t)
	if _, err := NewLoginMethods(st, nil).QQCreate(context.Background()); err == nil {
		t.Fatal("缺客户端应报错")
	}
}

func TestLoginMethodsQQPollWaiting(t *testing.T) {
	st := openStore(t)
	c := &fakeLMClient{providerResp: &apiutil.ProviderResponse{Bytes: []byte(`ptuiCB('66','0','','0','unit','');`)}}
	s := NewLoginMethods(st, c)
	sess := login_qq_qr_create.Session{XLoginURL: "u", PtLoginSig: "s", Qrsig: "q", Cookie: "c", OpenloginData: "d"}
	status, err := s.QQPoll(context.Background(), sess)
	if err != nil {
		t.Fatal(err)
	}
	if status.State != domain.QrStateWaiting {
		t.Fatalf("state=%v", status.State)
	}
	if c.providerCalls != 1 {
		t.Fatalf("providerCalls=%d", c.providerCalls)
	}
}

func TestLoginMethodsWXPollWaiting(t *testing.T) {
	st := openStore(t)
	c := &fakeLMClient{providerResp: &apiutil.ProviderResponse{Bytes: []byte(`{"wx_errcode":408}`)}}
	s := NewLoginMethods(st, c)
	status, err := s.WXPoll(context.Background(), "uuid-1")
	if err != nil {
		t.Fatal(err)
	}
	if status.State != domain.QrStateWaiting {
		t.Fatalf("state=%v", status.State)
	}
}

func TestLoginMethodsSaveAuthorization(t *testing.T) {
	st := openStore(t)
	s := NewLoginMethods(st, &fakeLMClient{})
	refresh := "refresh-1"
	if err := s.saveAuthorization(&domain.LoginAuthorization{UserID: 7, Token: "tok", Nickname: "昵称", RefreshCredential: &refresh}); err != nil {
		t.Fatal(err)
	}
	creds, found, err := LoadCredentials(st)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if creds.UserID != 7 || creds.Token != "tok" || creds.Nickname != "昵称" || creds.RefreshCredential != refresh {
		t.Fatalf("creds=%+v", creds)
	}
}
