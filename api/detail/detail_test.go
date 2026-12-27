package detail

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	ep  apiutil.Endpoint
	raw []byte
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.ep = ep
	return f.raw, nil
}

func TestDataSuccess(t *testing.T) {
	d, err := Data([]byte(`{"status":1,"error_code":0,"data":{"a":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if Number(Obj(d)["a"]) == nil || *Number(Obj(d)["a"]) != 1 {
		t.Fatalf("data: %+v", d)
	}
}

func TestDataErrcodeMessage(t *testing.T) {
	_, err := Data([]byte(`{"status":0,"errcode":35005,"errmsg":"no login"}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() == "" {
		t.Fatal("empty error")
	}
}

func TestReadWebAddsSrcappid(t *testing.T) {
	c := &fakeClient{raw: []byte(`{}`)}
	if _, err := Read(context.Background(), c, apiutil.Identity{}, apiutil.OriginWebGateway, "/p", map[string]string{"x": "1"}, nil); err != nil {
		t.Fatal(err)
	}
	if c.ep.Params["srcappid"] != "2919" || c.ep.Method != "GET" {
		t.Fatalf("web read: %+v", c.ep)
	}
	// 非 web 不加 srcappid；post 非 nil 用 POST。
	if _, err := Read(context.Background(), c, apiutil.Identity{}, apiutil.OriginGateway, "/p", nil, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.ep.Params["srcappid"]; ok || c.ep.Method != "POST" {
		t.Fatalf("gateway post: %+v", c.ep)
	}
}

func TestHelpers(t *testing.T) {
	if len(Rows(nil)) != 0 || len(Obj(nil)) != 0 {
		t.Fatal("nil helpers should be empty")
	}
	if Text(float64(1)) == "" {
		t.Fatal("Text number empty")
	}
	if Raw(map[string]any{"k": "v"}) == nil {
		t.Fatal("Raw nil")
	}
}
