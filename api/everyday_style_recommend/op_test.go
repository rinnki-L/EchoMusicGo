package everyday_style_recommend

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
	raw := []byte(`{"status":1,"error_code":0,"data":{"song_list":[],"tag_info":[{"name":"流派","child":[{"id":"1","name":"摇滚","default":1}]}]}}`)
	got, err := Convert(raw)
	if err != nil || len(got.Groups) != 1 || got.Groups[0].Child[0].Name != "摇滚" {
		t.Fatalf("convert: %+v %v", got, err)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"song_list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{TagIDs: []string{"1", "2"}}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Params["tagids"] != "1,2" || string(ep.Body) != `{}` {
		t.Fatalf("endpoint: %+v", ep)
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{TagIDs: []string{"bad!"}}); err == nil {
		t.Fatal("bad tag should fail")
	}
}
