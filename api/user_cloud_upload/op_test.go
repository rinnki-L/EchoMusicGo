package user_cloud_upload

import (
	"context"
	"encoding/base64"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

func TestHostAcceptsOnlyBssOrigins(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"bssulbig.kugou.com", "https://bssulbig.kugou.com"},
		{"http://BSS-01.service.kugou.com/", "https://bss-01.service.kugou.com"},
		{"https://bss.kugou.com:443", "https://bss.kugou.com"},
	} {
		got, err := host(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("host(%q)=%q,%v want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{
		"gateway.kugou.com", "bss.bad.kugou.com", "bss.kugou.com.evil.com",
		"evilbss.kugou.com", "bss.kugou.com:8080", "ftp://bss.kugou.com",
		"https://user@bss.kugou.com", "bss.kugou.com/path", "bss.kugou.com#fragment",
	} {
		if _, err := host(in); err == nil {
			t.Fatalf("host(%q) 应失败", in)
		}
	}
}

func TestDecodePartBounds(t *testing.T) {
	ok := base64.StdEncoding.EncodeToString(make([]byte, 13))
	if _, err := decodePart(ok, 2); err != nil {
		t.Fatalf("valid part rejected: %v", err)
	}
	big := base64.StdEncoding.EncodeToString(make([]byte, partBytes+1))
	for _, tc := range []struct {
		data string
		part uint32
	}{
		{"", 1}, {"!", 1}, {base64.StdEncoding.EncodeToString([]byte{1}), 0},
		{base64.StdEncoding.EncodeToString([]byte{1}), 101}, {big, 1},
	} {
		if _, err := decodePart(tc.data, tc.part); err == nil {
			t.Fatalf("decodePart(%d) 应失败", tc.part)
		}
	}
}

func TestConvertAddAcknowledgementAndAuth(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":{"list":null}}`,
	} {
		ack, err := ConvertAdd([]byte(raw))
		if err != nil {
			t.Fatalf("convert_add(%s): %v", raw, err)
		}
		if len(ack.List) != 0 || ack.Counters.ListCount != nil {
			t.Fatalf("ack not empty: %+v", ack)
		}
	}
	if _, err := ConvertBss([]byte(`{"status":0,"error_code":20017}`)); err == nil || err.Kind != apierr.KindAuthentication {
		t.Fatalf("20017 should be authentication, got %+v", err)
	}
}

func TestBssStagesUnsupportedWithoutTransport(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d", GUID: "g"}
	q := Query{Stage: StageAuth, Hash: "0123456789abcdef0123456789abcdef"}
	_, err := Execute(context.Background(), &modeNoop{}, nil, id, q)
	if err == nil || err.Kind != apierr.KindUnsupported {
		t.Fatalf("auth without transport should be unsupported, got %+v", err)
	}
	// 非法 hash 应在传输前被拒（input，而非 unsupported）。
	_, err = Execute(context.Background(), &modeNoop{}, nil, id, Query{Stage: StageAuth, Hash: "bad"})
	if err == nil || err.Kind != apierr.KindInput {
		t.Fatalf("invalid hash should be input error, got %+v", err)
	}
}

type modeNoop struct{}

func (modeNoop) RequestEndpointMode(context.Context, apiutil.Identity, apiutil.Endpoint, apiutil.RequestMode) ([]byte, error) {
	return nil, nil
}
