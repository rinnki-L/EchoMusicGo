package rank_list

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

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"info":[{"rankid":1,"rankname":"榜","imgurl":"http://x/{size}","update_frequency":"日"}]}}`)
	got, err := Convert(raw)
	if err != nil || len(got) != 1 || got[0].Title != "榜" {
		t.Fatalf("convert: %+v %v", got, err)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"info":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/ocean/v6/rank/list" {
		t.Fatalf("path=%q", ep.Path)
	}
}
