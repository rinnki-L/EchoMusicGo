package ai_free_scene_recommend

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

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"is_end":1,"cur_mark":"m","list":[
	  {"alg_path":"p1","mixsongid":"1001","songname":"歌","author_name":"歌手",
	   "album_info":{"album_id":"9","album_name":"专辑","sizable_cover":"http://c/{size}.jpg"},
	   "audio_info":{"hash":"H","hash_128":"H128","timelength":200000,"privilege":8}}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Songs) != 1 || got.Songs[0].Song.Title != "歌" || got.Songs[0].Song.ID != "1001" {
		t.Fatalf("songs: %+v", got.Songs)
	}
	if got.Songs[0].AlgPath == nil || *got.Songs[0].AlgPath != "p1" {
		t.Fatalf("alg path: %+v", got.Songs[0].AlgPath)
	}
	if got.IsEnd == nil || *got.IsEnd != 1 {
		t.Fatalf("is_end: %+v", got.IsEnd)
	}
}

func TestConvertNameFallback(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[
	  {"mixsongid":"7","ori_audio_name":"原名","suffix_audio_name":"Live",
	   "audio_info":{"hash":"H"}}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Songs[0].Song.Title != "原名 (Live)" {
		t.Fatalf("fallback title: %q", got.Songs[0].Song.Title)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{TagID: 12}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/concepts/v1/scene/concept_scene_song" || ep.Params["clientver"] != "11621" || ep.Params["tagid"] != "12" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{TagID: 0}); err == nil {
		t.Fatal("tagid=0 should fail")
	}
}

func TestHandlerRegisters(t *testing.T) {
	entry, ok := api.Lookup(api.OpAIFreeSceneRecommend)
	if !ok {
		t.Fatal("ai_free_scene_recommend 未注册")
	}
	q := entry.NewQuery().(*Query)
	q.TagID = 12
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[{"mixsongid":"1","songname":"A"}]}}`)}
	dto, err := entry.Handler(context.Background(), c, apiutil.Identity{}, q)
	if err != nil {
		t.Fatal(err)
	}
	if songs, ok := dto.(*Songs); !ok || len(songs.Songs) != 1 {
		t.Fatalf("dto: %+v", dto)
	}
}
