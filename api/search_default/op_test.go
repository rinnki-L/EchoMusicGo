package search_default

import (
	"context"
	"strings"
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

func TestConvert(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"errcode":0,"data":{"ads":[{"id":1,"title":"t","main_title":"m","sub_title":"s","jumpType":"j","unifiedUrl":"u"}],"fallback":null}}`))
	if err != nil || len(got.Promotions) != 1 || got.Promotions[0].Title != "t" {
		t.Fatalf("convert: %+v %v", got, err)
	}
	if got.FallbackExtension != nil {
		t.Fatal("fallback should be nil")
	}
}

func TestExecuteBody(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"ads":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 42}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	body := string(ep.Body)
	if !strings.Contains(body, `"userid":42`) || !strings.Contains(body, `"vip_type":65530`) || !strings.Contains(body, `"bitmap":2`) {
		t.Fatalf("body mismatch: %s", body)
	}
	if ep.Params["clientver"] != "12329" {
		t.Fatalf("params: %+v", ep.Params)
	}
}
