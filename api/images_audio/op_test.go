package images_audio

import (
	"context"
	"strings"
	"testing"

	"probe/apiutil"
)

const validHash = "abcdef0123456789abcdef0123456789"

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestClearDefaults(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestExecuteAssemblesClearDefaultsRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[[]]}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{
		Resources: []Resource{{AudioID: 12, Hash: validHash, Filename: "a.flac"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0]) != 0 {
		t.Fatalf("convert=%+v", got)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginArtistImages || ep.Path != "/v2/author_image/audio" || ep.Method != "GET" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Params["appid"] != "3116" || ep.Params["clientver"] != "11440" ||
		ep.Params["isCdn"] != "1" || ep.Params["publish_time"] != "1" || ep.Params["show_authors"] != "1" {
		t.Fatalf("params=%v", ep.Params)
	}
	if ep.Params["count"] != "5" {
		t.Fatalf("count 默认值=%q，期望 5", ep.Params["count"])
	}
	wantData := `[{"audio_id":"12","hash":"` + validHash + `","album_audio_id":0,"filename":"a.flac"}]`
	if ep.Params["data"] != wantData {
		t.Fatalf("data=%q，期望 %q", ep.Params["data"], wantData)
	}
}

func TestExecuteRejectsInvalidInputWithoutRequest(t *testing.T) {
	c := &fakeClient{}
	longName := strings.Repeat("x", 16385)
	cases := []Query{
		{Count: 5},
		{Resources: []Resource{{Hash: validHash}}, Count: 51},
		{Resources: []Resource{{Hash: "bad"}}, Count: 5},
		{Resources: []Resource{{Hash: validHash, Filename: longName}}, Count: 5},
	}
	for _, q := range cases {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Errorf("Query=%+v 应报输入错误", q)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestExecuteAcceptsResourceLimit(t *testing.T) {
	resources := make([]Resource, 100)
	for i := range resources {
		resources[i] = Resource{Hash: validHash}
	}
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Resources: resources, Count: 50}); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("边界值应放行，请求次数=%d", len(c.endpoints))
	}
}
