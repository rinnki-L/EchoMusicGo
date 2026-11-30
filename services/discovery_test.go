package services

import (
	"context"
	"testing"
	"time"

	"probe/apierr"
)

const rankListJSON = `{"status":1,"error_code":0,"data":{"info":[
	{"rankid":1,"rankname":"飙升榜","imgurl":"http://img/{size}/r.jpg","intro":"说明",
	 "update_frequency":"每天","ranktype":2,"rank_id_publish_date":"2026-11-30"}
]}}`

const topPlaylistJSON = `{"status":1,"error_code":0,"data":{"special_list":[
	{"global_collection_id":"g-1","specialname":"推荐歌单","nickname":"作者","imgurl":"http://img/x.jpg",
	 "specialid":5,"tags":[{"tag_id":1,"tag_name":"流行"}]}
]}}`

const dailyJSON = `{"status":1,"error_code":0,"data":{
	"song_list":[{"album_audio_id":"12","songname":"每日一首","timelength":100}],
	"creation_date":"今天","sub_title":"推荐"}}`

func TestDiscoveryRanksCacheAndClone(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &fakeClient{responses: [][]byte{
		[]byte(rankListJSON), []byte(rankListJSON),
	}}
	d := NewDiscovery(st, c, func() time.Time { return now })

	ranks, err := d.Ranks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ranks) != 1 || ranks[0].Title != "飙升榜" {
		t.Fatalf("榜单不符: %+v", ranks)
	}
	if c.endpoints[0].Path != "/ocean/v6/rank/list" {
		t.Fatalf("榜单端点不符: %+v", c.endpoints[0])
	}

	// 命中缓存：不再请求，且改返回值不污染缓存。
	ranks[0].Title = "被改过"
	again, err := d.Ranks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("TTL 内应命中缓存，实际请求 %d 次", len(c.endpoints))
	}
	if again[0].Title != "飙升榜" {
		t.Fatalf("缓存被调用方污染: %q", again[0].Title)
	}

	// 过期后重新请求。
	now = now.Add(defaultDiscoveryTTL + time.Second)
	if _, err := d.Ranks(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("TTL 过期后应重新请求，实际 %d 次", len(c.endpoints))
	}
}

func TestDiscoveryTopPlaylistsCacheAndValidation(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &fakeClient{responses: [][]byte{
		[]byte(topPlaylistJSON), []byte(topPlaylistJSON),
	}}
	d := NewDiscovery(st, c, func() time.Time { return now })

	cards, err := d.TopPlaylists(context.Background(), "660")
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 || cards[0].Title != "推荐歌单" || len(cards[0].Metadata.Tags) != 1 {
		t.Fatalf("推荐歌单不符: %+v", cards)
	}
	if ep := c.endpoints[0]; ep.Path != "/v2/special_recommend" {
		t.Fatalf("推荐歌单端点不符: %+v", ep)
	}

	if _, err := d.TopPlaylists(context.Background(), "660"); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("同分类应命中缓存，实际 %d 次", len(c.endpoints))
	}

	// 非法分类由 api 层校验，不缓存也不请求。
	_, err = d.TopPlaylists(context.Background(), "not-a-number")
	if err == nil {
		t.Fatal("非法分类应报错")
	}
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindInput {
		t.Fatalf("应为 input 错误，实际 %v", err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("非法分类不应发请求，实际 %d 次", len(c.endpoints))
	}

	// 不同分类是不同缓存 key。
	if _, err := d.TopPlaylists(context.Background(), "661"); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("不同分类应各自请求，实际 %d 次", len(c.endpoints))
	}
}

func TestDiscoveryDailyRecommendationsCache(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &fakeClient{responses: [][]byte{[]byte(dailyJSON)}}
	d := NewDiscovery(st, c, func() time.Time { return now })

	daily, err := d.DailyRecommendations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(daily.Songs) != 1 || daily.Songs[0].Title != "每日一首" || daily.Date != "今天" {
		t.Fatalf("每日推荐不符: %+v", daily)
	}
	if ep := c.endpoints[0]; ep.Path != "/everyday_song_recommend" || ep.Params["platform"] != "ios" {
		t.Fatalf("每日推荐端点不符: %+v", ep)
	}

	daily.Songs[0].Title = "被改过"
	again, err := d.DailyRecommendations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("应命中缓存，实际 %d 次", len(c.endpoints))
	}
	if again.Songs[0].Title != "每日一首" {
		t.Fatalf("缓存被调用方污染: %q", again.Songs[0].Title)
	}
}

func TestDiscoveryTTLZeroDisablesCache(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(rankListJSON), []byte(rankListJSON),
	}}
	d := NewDiscovery(st, c, nil)
	d.SetTTL(0)

	for i := 0; i < 2; i++ {
		if _, err := d.Ranks(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("禁用缓存后每次都应请求，实际 %d 次", len(c.endpoints))
	}
}

func TestDiscoveryRequiresClient(t *testing.T) {
	st := openStore(t)
	d := NewDiscovery(st, nil, nil)
	if _, err := d.Ranks(context.Background()); err == nil {
		t.Fatal("缺客户端应报错")
	}
}
