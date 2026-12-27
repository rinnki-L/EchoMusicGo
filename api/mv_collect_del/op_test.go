package mv_collect_del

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
	if ep.Origin != apiutil.OriginVideoCollect || ep.Path != "/v1/cancel_collect" || ep.Method != "POST" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Headers["User-Agent"] != "Android9-1070-${clientver}-18-0-MV/UnCare-wifi" {
		t.Fatalf("UA=%q", ep.Headers["User-Agent"])
	}
	if captured == nil || ep.Params["p"] != videokit.UpperASCII(captured.Portrait) {
		t.Fatalf("p=%q", ep.Params["p"])
	}
	if !bytes.Equal(ep.Body, captured.Body) {
		t.Fatalf("body 不一致")
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	c := &cloudClient{raw: []byte(`{"status":1}`)}
	_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 1})
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("err=%v，期望 input", err)
	}
	if c.call != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}

func TestExecuteErrorPaths(t *testing.T) {
	oldEnvelope, oldTHash, oldNow := newEnvelope, newTHash, nowSeconds
	t.Cleanup(func() { newEnvelope, newTHash, nowSeconds = oldEnvelope, oldTHash, oldNow })
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}

	newEnvelope = func(any, uint64, string) (*apiutil.PlaylistEnvelope, error) {
		return nil, apierr.New(apierr.KindInternal, "boom")
	}
	if _, err := Execute(context.Background(), &cloudClient{}, id, Query{ID: 1}); err == nil {
		t.Fatal("信封构造失败应报错")
	}

	newEnvelope = apiutil.NewPlaylistEnvelope
	newTHash = func() (string, error) { return "", apierr.New(apierr.KindInternal, "boom") }
	if _, err := Execute(context.Background(), &cloudClient{}, id, Query{ID: 1}); err == nil {
		t.Fatal("THash 失败应报错")
	}

	newTHash = func() (string, error) { return "1", nil }
	if _, err := Execute(context.Background(), &cloudClient{err: context.DeadlineExceeded}, id, Query{ID: 1}); err == nil {
		t.Fatal("传输失败应透传")
	}
	if _, err := Execute(context.Background(), &cloudClient{raw: []byte("garbage")}, id, Query{ID: 1}); err == nil {
		t.Fatal("非法密文应报错")
	}
}
