package artist_unfollow

import (
	"context"
	"encoding/json"
	"testing"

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

func TestConvert(t *testing.T) {
	for _, raw := range []string{`{"status":1}`, `{"code":200}`, `{"error_code":0}`} {
		st, err := Convert([]byte(raw))
		if err != nil || st.Following {
			t.Fatalf("%s: st=%+v err=%v", raw, st, err)
		}
	}
	if _, err := Convert([]byte(`{"status":0,"code":501}`)); err == nil || *err.Code != 501 {
		t.Fatalf("business: %v", err)
	}
}

func TestExecuteUnfollowNoParams(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{ID: 88}, 1700000000); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	ep := m.gotEP
	if ep.Path != "/followservice/v3/unfollow_singer" || len(ep.Params) != 0 {
		t.Fatalf("ep=%+v", ep)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body.SingerID != 88 || body.Source != 7 {
		t.Fatalf("body=%+v", body)
	}
}
