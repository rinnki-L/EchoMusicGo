package song_ranking_filter

import (
	"context"
	"testing"

	"probe/api"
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

func TestNewQueryDefaults(t *testing.T) {
	entry, ok := api.Lookup(api.OpSongRankingFilter)
	if !ok {
		t.Fatal("song_ranking_filter 未注册")
	}
	q := entry.NewQuery().(*Query)
	if q.Page != 1 || q.PageSize != 30 {
		t.Fatalf("NewQuery 默认值不符: page=%d pagesize=%d", q.Page, q.PageSize)
	}
}

func TestExecuteBuildsRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioID: 123, Page: 1, PageSize: 30}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/grow/v1/song_ranking/unlock/v2/ranking_filter" || ep.Method != "GET" {
		t.Fatalf("端点不符: %+v", ep)
	}
	if ep.Params["album_audio_id"] != "123" || ep.Params["page"] != "1" || ep.Params["pagesize"] != "30" {
		t.Fatalf("默认参数不符: %+v", ep.Params)
	}
}

// TestExecuteExplicitZeroPaging 对齐上游：显式 0 原样发送，不归一成 1/30。
func TestExecuteExplicitZeroPaging(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioID: 9, Page: 0, PageSize: 0}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Params["page"] != "0" || ep.Params["pagesize"] != "0" {
		t.Fatalf("显式 0 应原样发送: %+v", ep.Params)
	}
}

func TestExecuteExplicitPaging(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioID: 9, Page: 3, PageSize: 15}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Params["page"] != "3" || ep.Params["pagesize"] != "15" {
		t.Fatalf("显式分页不符: %+v", ep.Params)
	}
}

func TestRegisteredHandler(t *testing.T) {
	entry, ok := api.Lookup(api.OpSongRankingFilter)
	if !ok {
		t.Fatal("song_ranking_filter 未注册")
	}
	q := entry.NewQuery().(*Query)
	q.AlbumAudioID = 5
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[{"platform":1}]}}`)}
	dto, err := entry.Handler(context.Background(), c, apiutil.Identity{}, q)
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	ranking, ok := dto.(*Ranking)
	if !ok || len(ranking.List) != 1 {
		t.Fatalf("Handler 返回不符: %#v", dto)
	}
	if _, err := entry.Handler(context.Background(), c, apiutil.Identity{}, "wrong"); err == nil {
		t.Fatal("查询类型不匹配应报错")
	}
}
