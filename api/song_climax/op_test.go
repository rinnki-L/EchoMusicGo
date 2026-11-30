package song_climax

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

const H = "abcdef0123456789abcdef0123456789"

func TestConvert(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":[{"start_time":"1000","end_time":2000,"hash":"` + H + `"},{}]}`))
	if err != nil || len(got) != 1 || got[0].StartMS == nil || *got[0].StartMS != 1000 {
		t.Fatalf("convert: %+v %v", got, err)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Hash: H}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginClimax || ep.Headers["kg-thash"] != "5d816a0" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Hash: "bad"}); err == nil {
		t.Fatal("bad hash should fail")
	}
}
