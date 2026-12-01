package login_wx_check

import (
	"context"
	"errors"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

func TestConvertMapping(t *testing.T) {
	cases := map[int64]string{
		408: "waiting",
		404: "scanned",
		402: "expired",
		403: "expired",
	}
	for code, want := range cases {
		st, err := Convert([]byte(`{"wx_errcode":` + itoa(code) + `,"wx_code":""}`))
		if err != nil || st.State != want || st.Code != nil {
			t.Fatalf("code %d → %+v (%v), want %q", code, st, err, want)
		}
	}
	st, err := Convert([]byte(`{"wx_errcode":405,"wx_code":"wxcode-1"}`))
	if err != nil || st.State != "provider_code" || st.Code == nil || *st.Code != "wxcode-1" {
		t.Fatalf("405 → %+v err=%v", st, err)
	}
	if _, err := Convert([]byte(`{"wx_errcode":405,"wx_code":""}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindProvider {
		t.Fatalf("405 空 code 应 provider: %v", err)
	}
	if _, err := Convert([]byte(`{"wx_errcode":500}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindProvider {
		t.Fatalf("未知 code 应 provider: %v", err)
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

func TestExecuteValidation(t *testing.T) {
	f := &fakeProvider{err: errors.New("should not be called")}
	if _, err := Execute(context.Background(), f, Query{Key: ""}); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("空 key 应 input: %v", err)
	}
	if f.calls != 0 {
		t.Fatal("校验失败不应发请求")
	}
}

func TestExecuteWaiting(t *testing.T) {
	f := &fakeProvider{resp: &apiutil.ProviderResponse{Bytes: []byte(`{"wx_errcode":408}`)}}
	st, err := Execute(context.Background(), f, Query{Key: "uuid-1"})
	if err != nil || st.State != "waiting" {
		t.Fatalf("st=%+v err=%v", st, err)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}
