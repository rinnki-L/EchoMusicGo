package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"probe/apierr"
	"probe/apiutil"
)

// discoveryFake 记录每次 RequestDiscovery 的 Endpoint，按预设响应返回。
type discoveryFake struct {
	responses [][]byte
	endpoints []apiutil.Endpoint
}

func (f *discoveryFake) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	i := len(f.endpoints) - 1
	if i >= len(f.responses) {
		return nil, apierr.New(apierr.KindInternal, "unexpected extra call")
	}
	return f.responses[i], nil
}

func TestYouthListenRankMapsSongs(t *testing.T) {
	st := loginStore(t)
	c := &discoveryFake{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{
		"listen_total":500,"total_week":12,"total_history":9,
		"lists":[{"album_audio_id":"7001","name":"周杰伦 - 晴天","singername":"周杰伦","album_name":"叶惠美","hash":"H1","duration":269000,"image":"https://img/x.jpg"}]}}`)}}
	rank, err := NewYouthHistory(st, c).ListenRank(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rank.Songs) != 1 {
		t.Fatalf("songs=%d", len(rank.Songs))
	}
	if rank.Songs[0].ID != "7001" || rank.Songs[0].Title != "晴天" || rank.Songs[0].Hash != "H1" {
		t.Fatalf("song=%+v", rank.Songs[0])
	}
	if rank.ListenTotal == nil || *rank.ListenTotal != 500 {
		t.Fatalf("listen_total=%v", rank.ListenTotal)
	}
	if c.endpoints[0].Path != "/v3/get_list" || c.endpoints[0].Origin != apiutil.OriginListenService {
		t.Fatalf("endpoint=%+v", c.endpoints[0])
	}
}

func TestYouthPlayHistoryMapsPlayedAt(t *testing.T) {
	st := loginStore(t)
	c := &discoveryFake{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{"userid":"1","bp":"NEXT",
		"songs":[{"mxid":"8001","ot":1700000000,"pc":3,"op":1,"info":{"name":"歌","singername":"人","hash":"H2","timelen":1000}}]}}`)}}
	page, err := NewYouthHistory(st, c).PlayHistory(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if page.Cursor != "NEXT" {
		t.Fatalf("cursor=%q", page.Cursor)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items=%d", len(page.Items))
	}
	item := page.Items[0]
	if item.Song.ID != "8001" || item.PlayCount == nil || *item.PlayCount != 3 {
		t.Fatalf("item=%+v", item)
	}
	if !item.PlayedAt.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("played_at=%v", item.PlayedAt)
	}
}

func TestYouthUploadPlayedSendsBatch(t *testing.T) {
	st := loginStore(t)
	c := &discoveryFake{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{"bp":"C"}}`)}}
	if err := NewYouthHistory(st, c).UploadPlayed(context.Background(), []uint64{1, 2}, 1700000000); err != nil {
		t.Fatal(err)
	}
	if c.endpoints[0].Path != "/playhistory/youth/v1/upload_songs" {
		t.Fatalf("path=%s", c.endpoints[0].Path)
	}
	body := string(c.endpoints[0].Body)
	if !strings.Contains(body, `"op":1`) || !strings.Contains(body, `"mxid":1`) {
		t.Fatalf("body=%s", body)
	}
}

func TestYouthHistoryRequiresLogin(t *testing.T) {
	st := openStore(t)
	c := &discoveryFake{}
	_, err := NewYouthHistory(st, c).ListenRank(context.Background(), 0)
	if _, ok := err.(*apierr.ApiError); !ok {
		t.Fatalf("want ApiError, got %T", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatal("未登录不应发请求")
	}
}
