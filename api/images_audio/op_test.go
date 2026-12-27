package images_audio

import (
	"context"
	"strings"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
	usedClear bool
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func (f *fakeClient) RequestClearDefaults(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.usedClear = true
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestExecuteBuildsRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	q := Query{Resources: []Resource{{
		AudioID: 123, Hash: "0123456789abcdef0123456789abcdef", Filename: "f",
	}}}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err != nil {
		t.Fatal(err)
	}
	if !c.usedClear {
		t.Fatal("应走 clear_defaults 传输")
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginArtistImages || ep.Path != "/v2/author_image/audio" || ep.Method != "GET" {
		t.Fatalf("端点不符: %+v", ep)
	}
	if ep.Params["appid"] != "3116" || ep.Params["clientver"] != "11440" || ep.Params["isCdn"] != "1" ||
		ep.Params["publish_time"] != "1" || ep.Params["show_authors"] != "1" || ep.Params["count"] != "5" {
		t.Fatalf("固定参数不符: %+v", ep.Params)
	}
	wantData := `[{"audio_id":"123","hash":"0123456789abcdef0123456789abcdef","album_audio_id":0,"filename":"f"}]`
	if ep.Params["data"] != wantData {
		t.Fatalf("data 参数不符:\n got=%s\nwant=%s", ep.Params["data"], wantData)
	}
}

func TestExecuteValidation(t *testing.T) {
	cases := []struct {
		name string
		q    Query
	}{
		{"empty", Query{Count: 5}},
		{"count-zero", Query{Resources: []Resource{{Hash: "0123456789abcdef0123456789abcdef"}}}}, // Count 0→5，ok
		{"bad-hash", Query{Count: 5, Resources: []Resource{{Hash: "short"}}}},
		{"count-high", Query{Count: 51, Resources: []Resource{{Hash: "0123456789abcdef0123456789abcdef"}}}},
		{"filename-long", Query{Count: 5, Resources: []Resource{{Hash: "0123456789abcdef0123456789abcdef", Filename: strings.Repeat("a", 16385)}}}},
	}
	for _, tc := range cases {
		c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
		_, err := Execute(context.Background(), c, apiutil.Identity{}, tc.q)
		if tc.name == "count-zero" {
			// 0 视为默认 5，不应报错。
			if err != nil {
				t.Fatalf("count-zero 应通过: %v", err)
			}
			continue
		}
		if err == nil {
			t.Fatalf("%s 应报错", tc.name)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%s 应为 input 错误，得 %T %v", tc.name, err, err)
		}
		if len(c.endpoints) != 0 {
			t.Fatalf("%s 校验失败不应发请求", tc.name)
		}
	}
}

func TestRegisteredHandler(t *testing.T) {
	entry, ok := api.Lookup(api.OpImagesAudio)
	if !ok {
		t.Fatal("images_audio 未注册")
	}
	q := entry.NewQuery().(*Query)
	q.Resources = []Resource{{Hash: "0123456789abcdef0123456789abcdef"}}
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[[{"author_id":"a1"}]]}`)}
	dto, err := entry.Handler(context.Background(), c, apiutil.Identity{}, q)
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	groups, ok := dto.([][]ArtistImages)
	if !ok || len(groups) != 1 || len(groups[0]) != 1 {
		t.Fatalf("Handler 返回不符: %#v", dto)
	}
	if _, err := entry.Handler(context.Background(), c, apiutil.Identity{}, "wrong"); err == nil {
		t.Fatal("查询类型不匹配应报错")
	}
	// 缺少 clear_defaults 能力的客户端应报 internal。
	if _, err := entry.Handler(context.Background(), onlyEndpointClient{}, apiutil.Identity{}, q); err == nil {
		t.Fatal("缺少 clear_defaults 应报错")
	}
}

type onlyEndpointClient struct{}

func (onlyEndpointClient) RequestEndpoint(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return nil, nil
}
