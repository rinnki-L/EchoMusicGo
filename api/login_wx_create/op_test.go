package login_wx_create

import (
	"context"
	"errors"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

func TestConvert(t *testing.T) {
	s, err := Convert([]byte(`{"errcode":0,"uuid":"u1","qrcode":{"qrcodebase64":"QUJD"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Key != "u1" || !strings.HasPrefix(s.ImageDataURL, "data:image/jpeg;base64,") {
		t.Fatalf("session=%+v", s)
	}
	if _, err := Convert([]byte(`{"errcode":40013}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("errcode 应 business: %v", err)
	}
	if _, err := Convert([]byte(`{"errcode":0,"qrcode":{"qrcodebase64":"x"}}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("缺 uuid 应 decode: %v", err)
	}
	if _, err := Convert([]byte(`{"errcode":0,"uuid":"u"}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("缺 qrcode 应 decode: %v", err)
	}
}

type fakeProvider struct {
	responses []*apiutil.ProviderResponse
	calls     int
}

func (f *fakeProvider) ProviderRequest(_ context.Context, _, _ string, _ map[string]string) (*apiutil.ProviderResponse, error) {
	i := f.calls
	f.calls++
	if i >= len(f.responses) {
		return nil, errors.New("unexpected extra call")
	}
	return f.responses[i], nil
}

func TestExecuteFlow(t *testing.T) {
	f := &fakeProvider{responses: []*apiutil.ProviderResponse{
		{Bytes: []byte(`{"access_token":"tok-1"}`)},
		{Bytes: []byte(`{"errcode":0,"ticket":"ticket-1"}`)},
		{Bytes: []byte(`{"errcode":0,"uuid":"uuid-1","qrcode":{"qrcodebase64":"QUJD"}}`)},
	}}
	s, err := Execute(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	if s.Key != "uuid-1" || f.calls != 3 {
		t.Fatalf("session=%+v calls=%d", s, f.calls)
	}
}
