package artist_follow

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type mockClient struct {
	calls int
	gotEP apiutil.Endpoint
	raw   []byte
}

func (m *mockClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.calls++
	m.gotEP = ep
	return m.raw, nil
}

func ident() apiutil.Identity {
	return apiutil.Identity{UserID: 7, Token: "unit-test-token-plain", MID: "m", DFID: "d"}
}

func TestConvertSuccessAlternatives(t *testing.T) {
	for _, raw := range []string{`{"status":1}`, `{"code":200}`, `{"error_code":0}`} {
		st, err := Convert([]byte(raw))
		if err != nil || !st.Following {
			t.Fatalf("%s: st=%+v err=%v", raw, st, err)
		}
	}
}

func TestConvertErrors(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":42}`))
	if err == nil || err.Kind != apierr.KindBusiness || *err.Code != 42 {
		t.Fatalf("business: %v", err)
	}
	// error_code 优先于 code。
	_, err = Convert([]byte(`{"status":0,"code":500,"error_code":42}`))
	if err == nil || *err.Code != 42 {
		t.Fatalf("error_code 优先: %v", err)
	}
	if _, err := Convert([]byte(`{"status":"bad"}`)); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("坏 status 应 decode: %v", err)
	}
}

func TestExecuteFollow(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{ID: 88}, 1700000000); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	ep := m.gotEP
	if ep.Path != "/followservice/v3/follow_singer" || ep.Params["clienttime"] != "1700000000" {
		t.Fatalf("ep=%+v", ep)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body.SingerID != 88 || body.UserID != 7 || body.Plat != 0 || body.Source != 7 || body.P == "" || body.Params == "" {
		t.Fatalf("body=%+v", body)
	}
}

func TestExecuteValidation(t *testing.T) {
	if _, err := Execute(context.Background(), &mockClient{}, ident(), Query{ID: 0}, 1); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("ID=0 应 input: %v", err)
	}
	if _, err := Execute(context.Background(), &mockClient{}, apiutil.Identity{Token: "t", MID: "m", DFID: "d"}, Query{ID: 1}, 1); err == nil {
		t.Fatal("期望未登录")
	}
}
