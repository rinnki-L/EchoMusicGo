package services

import (
	"context"
	"testing"

	"probe/apiutil"
)

// freeListenClient 同时实现 RequestEndpoint 与 RequestDiscovery，记录两种端点。
type freeListenClient struct {
	responses   [][]byte
	idx         int
	endpoints   []apiutil.Endpoint
	discoveries []apiutil.Endpoint
}

func (f *freeListenClient) next() []byte {
	body := f.responses[f.idx]
	f.idx++
	return body
}

func (f *freeListenClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.next(), nil
}

func (f *freeListenClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.discoveries = append(f.discoveries, ep)
	return f.next(), nil
}

func TestFreeListenScenesAndSongs(t *testing.T) {
	st := openStore(t)
	c := &freeListenClient{responses: [][]byte{
		[]byte(`{"status":1,"errcode":0,"data":{"scenes":[{"scene_id":"1","scene_name":"通勤","tagid":3,"sort":1}]}}`),
		[]byte(`{"status":1,"errcode":0,"data":{"list":[{"mixsongid":"9","songname":"场景歌","audio_info":{"hash":"H"}}]}}`),
	}}
	s := NewFreeListen(st, c)

	scenes, err := s.Scenes(context.Background())
	if err != nil || len(scenes) != 1 || scenes[0].Name != "通勤" {
		t.Fatalf("scenes: %+v %v", scenes, err)
	}
	if len(c.discoveries) != 1 || c.discoveries[0].Path != "/concepts/v1/scene_radio/config" {
		t.Fatalf("scene config should use RequestDiscovery: %+v", c.discoveries)
	}

	songs, err := s.SceneSongs(context.Background(), 3)
	if err != nil || len(songs) != 1 || songs[0].Title != "场景歌" {
		t.Fatalf("scene songs: %+v %v", songs, err)
	}
	if len(c.endpoints) != 1 || c.endpoints[0].Path != "/concepts/v1/scene/concept_scene_song" {
		t.Fatalf("scene songs endpoint: %+v", c.endpoints)
	}
}
