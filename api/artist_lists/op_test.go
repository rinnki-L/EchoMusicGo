package artist_lists

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestExecuteEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Sex: 2, Category: 5, Musician: 3}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/ocean/v6/singer/list" ||
		ep.Method != "GET" || ep.Router != "" {
		t.Fatalf("endpoint=%+v", ep)
	}
	want := map[string]string{
		"musician": "3", "sextype": "2", "showtype": "2", "type": "5", "hotsize": "100",
	}
	for key, value := range want {
		if ep.Params[key] != value {
			t.Errorf("params[%s]=%q，期望 %q", key, ep.Params[key], value)
		}
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeClient{}
	for _, q := range []Query{
		{Sex: 4}, {Category: 9}, {Musician: 1}, {Musician: 2},
	} {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Errorf("Query=%+v 应报错", q)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatal("校验失败不应发请求")
	}
}
