package user_cloud_match

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

type fakeClient struct {
	raw      []byte
	err      error
	calls    int
	endpoint apiutil.Endpoint
	mode     apiutil.RequestMode
}

func (c *fakeClient) RequestEndpointMode(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.calls++
	c.endpoint = ep
	c.mode = mode
	return c.raw, c.err
}

func testIdentity() apiutil.Identity {
	return apiutil.Identity{UserID: 42, Token: "TOKEN", MID: "MID", DFID: "DFID"}
}

func TestExecuteRequestShape(t *testing.T) {
	client := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	got, err := Execute(context.Background(), client, testIdentity(), Query{Hash: "ABCDEF0123456789ABCDEF0123456789"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Matches) != 0 || len(got.Extensions) != 1 {
		t.Fatalf("matches=%d extensions=%d", len(got.Matches), len(got.Extensions))
	}
	if client.calls != 1 {
		t.Fatalf("calls=%d", client.calls)
	}
	ep := client.endpoint
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/album_audio/audio" ||
		ep.Router != "kmr.service.kugou.com" || ep.Method != "POST" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if len(ep.Params) != 0 {
		t.Fatalf("params should be empty: %+v", ep.Params)
	}
	if client.mode != (apiutil.RequestMode{Cloud: true, ClearDefaults: true}) {
		t.Fatalf("mode=%+v", client.mode)
	}
	for _, key := range []string{"Content-Type", "clienttime", "kg-rc", "kg-thash", "kg-rec", "kg-rf"} {
		if ep.Headers[key] == "" {
			t.Fatalf("missing header %s: %+v", key, ep.Headers)
		}
	}

	parsed, perr := jsonutil.Parse(ep.Body)
	if perr != nil {
		t.Fatal(perr)
	}
	body, ok := parsed.(map[string]any)
	if !ok {
		t.Fatalf("body=%T", parsed)
	}
	if appid, _ := jsonutil.Unsigned(body["appid"]); appid != 3116 {
		t.Fatalf("appid=%v", body["appid"])
	}
	if clientver, _ := jsonutil.Unsigned(body["clientver"]); clientver != 11440 {
		t.Fatalf("clientver=%v", body["clientver"])
	}
	now, ok := jsonutil.Unsigned(body["clienttime"])
	if !ok {
		t.Fatalf("clienttime=%v", body["clienttime"])
	}
	if body["dfid"] != "DFID" || body["mid"] != "MID" {
		t.Fatalf("identity body=%+v", body)
	}
	if body["key"] != cloudlist.KeyedTime(now) {
		t.Fatalf("key=%v want %v", body["key"], cloudlist.KeyedTime(now))
	}
	if ep.Headers["clienttime"] != strconv.FormatUint(now, 10) {
		t.Fatalf("header clienttime=%v body=%v", ep.Headers["clienttime"], now)
	}
	rows, ok := body["data"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("data=%#v", body["data"])
	}
	if row, _ := rows[0].(map[string]any); row["hash"] != "abcdef0123456789abcdef0123456789" {
		t.Fatalf("hash should be lowercased: %#v", rows[0])
	}
	for _, key := range []string{"show_privilege", "show_author_alias", "show_rel_album_audio_info", "show_remarks"} {
		if v, ok := body[key].(json.Number); !ok || v != "0" {
			t.Fatalf("%s=%#v", key, body[key])
		}
	}
}

func TestExecuteValidation(t *testing.T) {
	client := &fakeClient{}
	if _, err := Execute(context.Background(), client, apiutil.Identity{}, Query{Hash: "0123456789abcdef0123456789abcdef"}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindAuthentication {
		t.Fatalf("anonymous should be authentication: %v", err)
	}
	if client.calls != 0 {
		t.Fatalf("anonymous should not call: %d", client.calls)
	}
	for _, hash := range []string{"", "zz", strings.Repeat("g", 32), "0123456789abcdef0123456789abcde"} {
		if _, err := Execute(context.Background(), client, testIdentity(), Query{Hash: hash}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
			t.Fatalf("hash %q should be input: %v", hash, err)
		}
	}
	if client.calls != 0 {
		t.Fatalf("invalid hash should not call: %d", client.calls)
	}
}

func TestExecutePropagatesAuthAndDecode(t *testing.T) {
	client := &fakeClient{raw: []byte(`{"status":0,"error_code":20017}`)}
	if _, err := Execute(context.Background(), client, testIdentity(), Query{Hash: "0123456789abcdef0123456789abcdef"}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindAuthentication {
		t.Fatalf("20017: %v", err)
	}
	client = &fakeClient{raw: []byte(`not json`)}
	if _, err := Execute(context.Background(), client, testIdentity(), Query{Hash: "0123456789abcdef0123456789abcdef"}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("decode: %v", err)
	}
	client = &fakeClient{err: context.DeadlineExceeded}
	if _, err := Execute(context.Background(), client, testIdentity(), Query{Hash: "0123456789abcdef0123456789abcdef"}); err == nil {
		t.Fatal("transport error should propagate")
	}
}

func TestExecuteDoesNotLeakToken(t *testing.T) {
	client := &fakeClient{raw: []byte(`not json`)}
	_, err := Execute(context.Background(), client, testIdentity(), Query{Hash: "0123456789abcdef0123456789abcdef"})
	if err == nil {
		t.Fatal("expected decode error")
	}
	if strings.Contains(err.Error(), "TOKEN") || strings.Contains(err.Error(), "signature") {
		t.Fatalf("error leaks credentials: %v", err)
	}
}
