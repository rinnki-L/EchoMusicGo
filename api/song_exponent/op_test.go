package song_exponent

import (
	"context"
	"errors"
	"testing"

	"probe/api"
	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	err       error
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, f.err
}

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"data":{"mixsongid":"9","rank":3,"rank_diff":-1,"exponent":12.5,"exponent_diff":"+2","listener_num":100}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "9" || got.Rank == nil || *got.Rank != 3 || got.IndexChange != "+2" || got.Listeners == nil || *got.Listeners != 100 {
		t.Fatalf("exponent: %+v", got)
	}
}

// TestConvertEmptyAndMissing 覆盖字段缺失 / 空 data：全部回落零值，不报错。
func TestConvertEmptyAndMissing(t *testing.T) {
	for _, raw := range []string{
		`{"status":1}`,
		`{"status":1,"data":{}}`,
		`{"status":1,"data":null}`,
	} {
		got, err := Convert([]byte(raw))
		if err != nil {
			t.Fatalf("convert(%s): %v", raw, err)
		}
		if got.ID != "" || got.Rank != nil || got.Listeners != nil || got.IndexChange != "" {
			t.Fatalf("convert(%s) 应为零值: %+v", raw, got)
		}
	}
}

// TestConvertErrors 覆盖业务失败 / 解码失败。
func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"errcode":5,"data":{}}`)); err == nil {
		t.Fatal("business failure should fail")
	}
	if _, err := Convert([]byte("not json")); err == nil {
		t.Fatal("decode failure should fail")
	}
}

func TestWebParams(t *testing.T) {
	if p := WebParams(apiutil.Identity{}); len(p) != 0 {
		t.Fatalf("anonymous params: %+v", p)
	}
	if p := WebParams(apiutil.Identity{UserID: 7}); p["user_id"] != "7" {
		t.Fatalf("login params: %+v", p)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{MixSongID: 9}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/count/v1/rank_audio/exponent" || ep.Params["scid"] != "0" || ep.Params["mixsongid"] != "9" {
		t.Fatalf("endpoint: %+v", ep)
	}
}

// TestExecuteTransportError 覆盖传输错误。
func TestExecuteTransportError(t *testing.T) {
	if _, err := Execute(context.Background(), &fakeClient{err: errors.New("boom")}, apiutil.Identity{}, Query{MixSongID: 9}); err == nil {
		t.Fatal("transport failure should fail")
	}
}

// TestHandler 覆盖 init() 注册的 Handler 闭包（正常 + 查询类型不匹配）。
func TestHandler(t *testing.T) {
	e, ok := api.Lookup(api.OpSongExponent)
	if !ok {
		t.Fatal("song_exponent 未注册")
	}
	if _, ok := e.NewQuery().(*Query); !ok {
		t.Fatalf("NewQuery 返回 %T", e.NewQuery())
	}
	c := &fakeClient{raw: []byte(`{"status":1,"data":{}}`)}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{}, &Query{MixSongID: 9}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{}, "wrong"); err == nil {
		t.Fatal("错误查询类型应失败")
	}
}
