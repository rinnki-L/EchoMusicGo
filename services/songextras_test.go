package services

// 歌曲长尾数据编排（privilege_lite / images_audio / song_climax / song_ranking_filter）测试。

import (
	"context"
	"testing"

	"probe/api/images_audio"
	"probe/api/privilege_lite"
	"probe/apiutil"
)

type extrasClient struct {
	responses [][]byte
	endpoints []apiutil.Endpoint
	clearUsed bool
	err       error
}

func (f *extrasClient) next() ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	i := len(f.endpoints) - 1
	if i < 0 || i >= len(f.responses) {
		return nil, context.DeadlineExceeded
	}
	return f.responses[i], nil
}

func (f *extrasClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.next()
}

func (f *extrasClient) RequestClearDefaults(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.clearUsed = true
	f.endpoints = append(f.endpoints, ep)
	return f.next()
}

func TestSongExtrasPrivileges(t *testing.T) {
	st := openStore(t)
	c := &extrasClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[
		{"hash":"0123456789abcdef0123456789abcdef","name":"歌","singername":"手",
		 "quality":"flac","privilege":10,"info":{"bitrate":320}}]}`)}}
	got, err := NewSongExtras(st, c).Privileges(context.Background(),
		[]privilege_lite.ResourceQuery{{Hash: "0123456789abcdef0123456789abcdef"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].DisplayName != "歌" || got[0].Primary.Privilege == nil || *got[0].Primary.Privilege != 10 {
		t.Fatalf("privileges 不符: %+v", got)
	}
	if c.endpoints[0].Path != "/v2/get_res_privilege/lite" || c.endpoints[0].Router != "media.store.kugou.com" {
		t.Fatalf("端点不符: %+v", c.endpoints[0])
	}
}

func TestSongExtrasArtistImages(t *testing.T) {
	st := openStore(t)
	c := &extrasClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[[{"author_id":"a1","author_name":"歌手"}]]}`)}}
	got, err := NewSongExtras(st, c).ArtistImages(context.Background(),
		[]images_audio.Resource{{AudioID: 1, Hash: "0123456789abcdef0123456789abcdef"}}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0]) != 1 || got[0][0].Name == nil || *got[0][0].Name != "歌手" {
		t.Fatalf("artist images 不符: %+v", got)
	}
	if !c.clearUsed {
		t.Fatal("images_audio 应走 clear_defaults")
	}
	if c.endpoints[0].Path != "/v2/author_image/audio" {
		t.Fatalf("端点不符: %+v", c.endpoints[0])
	}
}

func TestSongExtrasArtistImagesDefaultCount(t *testing.T) {
	st := openStore(t)
	c := &extrasClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[[]]}`)}}
	if _, err := NewSongExtras(st, c).ArtistImages(context.Background(),
		[]images_audio.Resource{{AudioID: 1, Hash: "0123456789abcdef0123456789abcdef"}}, 0); err != nil {
		t.Fatal(err)
	}
	if got := c.endpoints[0].Params["count"]; got != "5" {
		t.Fatalf("count=0 应由服务层默认 5，端点收到 %q", got)
	}
}

func TestSongExtrasClimax(t *testing.T) {
	st := openStore(t)
	c := &extrasClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[{"start_time":"1000","end_time":2000}]}`)}}
	got, err := NewSongExtras(st, c).Climax(context.Background(), "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].StartMS == nil || *got[0].StartMS != 1000 {
		t.Fatalf("climax 不符: %+v", got)
	}
}

func TestSongExtrasRankingFilter(t *testing.T) {
	st := openStore(t)
	c := &extrasClient{responses: [][]byte{[]byte(`{"status":1,"errcode":0,"data":{"list":[{"platform":1,"count":5}]}}`)}}
	got, err := NewSongExtras(st, c).RankingFilter(context.Background(), 123, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got.List) != 1 || got.List[0].Count == nil || *got.List[0].Count != 5 {
		t.Fatalf("ranking filter 不符: %+v", got)
	}
	if c.endpoints[0].Path != "/grow/v1/song_ranking/unlock/v2/ranking_filter" {
		t.Fatalf("端点不符: %+v", c.endpoints[0])
	}
}

func TestSongExtrasReadyAndInputErrors(t *testing.T) {
	// 缺存储 / 缺客户端 → ready 报错。
	if _, err := NewSongExtras(nil, &extrasClient{}).Privileges(context.Background(), nil); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := openStore(t)
	if _, err := NewSongExtras(st, nil).Climax(context.Background(), "x"); err == nil {
		t.Fatal("缺客户端应报错")
	}
	// input 错误透传（坏 hash）。
	if _, err := NewSongExtras(st, &extrasClient{}).Climax(context.Background(), "bad"); err == nil {
		t.Fatal("坏 hash 应报错")
	}
}
