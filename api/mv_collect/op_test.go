package mv_collect

import (
	"bytes"
	"context"
	"testing"

	"probe/api/videokit"
	"probe/apierr"
	"probe/apiutil"
)

type cloudClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *cloudClient) RequestCloud(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func TestExecuteAssembly(t *testing.T) {
	oldEnvelope, oldTHash, oldNow := newEnvelope, newTHash, nowSeconds
	t.Cleanup(func() { newEnvelope, newTHash, nowSeconds = oldEnvelope, oldTHash, oldNow })
	nowSeconds = func() uint64 { return 1700000000 }
	newTHash = func() (string, error) { return "12345", nil }
	var captured *apiutil.PlaylistEnvelope
	newEnvelope = func(value any, userID uint64, token string) (*apiutil.PlaylistEnvelope, error) {
		env, err := apiutil.PlaylistEnvelopeWithSeed(value, userID, token, "Ab12Cd")
		captured = env
		return env, err
	}

	id := apiutil.Identity{UserID: 9, Token: "tok", MID: "mid", DFID: "dfid"}
	c := &cloudClient{raw: []byte(`{"status":1,"error_code":0}`)}
	ack, err := Execute(context.Background(), c, id, Query{ID: 77})
	if err != nil || ack == nil || !ack.Accepted {
		t.Fatalf("ack=%v err=%v", ack, err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginVideoCollect || ep.Path != "/v1/collect" || ep.Method != "POST" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Headers["User-Agent"] != "Android9-1070-${clientver}-18-0-MV/Care-wifi" ||
		ep.Headers["KG-THash"] != "12345" || ep.Headers["Content-Type"] != "application/json" {
		t.Fatalf("headers=%v", ep.Headers)
	}
	if ep.Params["clienttime"] != "1700000000" || ep.Params["mid"] != "mid" || ep.Params["dfid"] != "dfid" ||
		ep.Params["clientver"] != "11440" || ep.Params["appid"] != "3116" || ep.Params["key"] != apiutil.TimestampKey(1700000000) {
		t.Fatalf("params=%v", ep.Params)
	}
	if captured == nil || ep.Params["p"] != videokit.UpperASCII(captured.Portrait) {
		t.Fatalf("p=%q，期望大写 portrait", ep.Params["p"])
	}
	if !bytes.Equal(ep.Body, captured.Body) {
		t.Fatalf("body 与信封不一致")
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
	}{
		{"anonymous", apiutil.Identity{}, Query{ID: 1}},
		{"zero-id", apiutil.Identity{UserID: 1, Token: "t"}, Query{ID: 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &cloudClient{raw: []byte(`{"status":1,"error_code":0}`)}
			_, err := Execute(context.Background(), c, tc.id, tc.q)
			if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
				t.Fatalf("err=%v，期望 input", err)
			}
			if c.call != 0 {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}

// withSeams 临时替换测试缝并在结束时恢复。
func withSeams(t *testing.T, now func() uint64, th func() (string, error), env func(any, uint64, string) (*apiutil.PlaylistEnvelope, error)) {
	t.Helper()
	oldEnvelope, oldTHash, oldNow := newEnvelope, newTHash, nowSeconds
	newEnvelope, newTHash, nowSeconds = env, th, now
	t.Cleanup(func() { newEnvelope, newTHash, nowSeconds = oldEnvelope, oldTHash, oldNow })
}

func TestExecuteErrorPaths(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}

	// 信封构造失败。
	withSeams(t, func() uint64 { return 1 }, videokit.RandomTHash,
		func(any, uint64, string) (*apiutil.PlaylistEnvelope, error) {
			return nil, apierr.New(apierr.KindInternal, "boom")
		})
	if _, err := Execute(context.Background(), &cloudClient{}, id, Query{ID: 1}); err == nil {
		t.Fatal("信封构造失败应报错")
	}

	// THash 生成失败。
	withSeams(t, func() uint64 { return 1 },
		func() (string, error) { return "", apierr.New(apierr.KindInternal, "boom") },
		apiutil.NewPlaylistEnvelope)
	if _, err := Execute(context.Background(), &cloudClient{}, id, Query{ID: 1}); err == nil {
		t.Fatal("THash 失败应报错")
	}

	// 传输失败。
	withSeams(t, func() uint64 { return 1 }, func() (string, error) { return "1", nil }, apiutil.NewPlaylistEnvelope)
	if _, err := Execute(context.Background(), &cloudClient{err: context.DeadlineExceeded}, id, Query{ID: 1}); err == nil {
		t.Fatal("传输失败应透传")
	}

	// 响应无法解密（首字节非 '{' 且非法密文）。
	withSeams(t, func() uint64 { return 1 }, func() (string, error) { return "1", nil }, apiutil.NewPlaylistEnvelope)
	if _, err := Execute(context.Background(), &cloudClient{raw: []byte("garbage")}, id, Query{ID: 1}); err == nil {
		t.Fatal("非法密文应报错")
	}
}
