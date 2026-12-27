package song_climax

import (
	"context"
	"testing"

	"probe/api"
	"probe/apierr"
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

const validHash = "0123456789abcdef0123456789abcdef"

func TestExecuteBuildsRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[{"start_time":"1000"}]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Hash: validHash}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginClimax || ep.Path != "/v1/audio_climax/audio" || ep.Method != "GET" {
		t.Fatalf("端点不符: %+v", ep)
	}
	if ep.Params["data"] != `[{"hash":"`+validHash+`"}]` {
		t.Fatalf("data 参数不符: %s", ep.Params["data"])
	}
	for k, want := range map[string]string{"kg-rc": "1", "kg-thash": "5d816a0", "kg-rec": "1", "kg-rf": "B9EDA08A64250DEFFBCADDEE00F8F25F"} {
		if ep.Headers[k] != want {
			t.Fatalf("header %s=%q，期望 %q", k, ep.Headers[k], want)
		}
	}
}

func TestExecuteInvalidHash(t *testing.T) {
	c := &fakeClient{}
	_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Hash: "bad"})
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("应 input 错误: %v", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatal("校验失败不应发请求")
	}
}

func TestRegisteredHandler(t *testing.T) {
	entry, ok := api.Lookup(api.OpSongClimax)
	if !ok {
		t.Fatal("song_climax 未注册")
	}
	q := entry.NewQuery().(*Query)
	q.Hash = validHash
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[{"start_time":1,"end_time":2}]}`)}
	dto, err := entry.Handler(context.Background(), c, apiutil.Identity{}, q)
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	segs, ok := dto.([]ClimaxSegment)
	if !ok || len(segs) != 1 {
		t.Fatalf("Handler 返回不符: %#v", dto)
	}
	if _, err := entry.Handler(context.Background(), c, apiutil.Identity{}, "wrong"); err == nil {
		t.Fatal("查询类型不匹配应报错")
	}
}
