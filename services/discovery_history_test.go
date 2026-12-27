package services

import (
	"context"
	"testing"
	"time"
)

const historyListJSON = `{"status":1,"error_code":0,"data":{"lists":[
	{"date":"20261221","history_name":"opaque","history_title":"昨日推荐"},
	{"date":"20261222","history_name":"today","history_title":"今天"}]}}`

const historySongsJSON = `{"status":1,"error_code":0,"data":{"lists":[
	{"song_list":[{"album_audio_id":"12","songname":"历史一首","timelength":100}]}]}}`

const moreJSON = `{"status":1,"error_code":0,"data":{
	"song_list":[{"album_audio_id":"13","songname":"追加一首","timelength":120}],
	"song_list_size":30}}`

func TestDailyHistoryAndMore(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &fakeClient{responses: [][]byte{
		[]byte(historyListJSON),  // DailyHistory
		[]byte(historySongsJSON), // DailyHistorySongs
		[]byte(moreJSON),         // DailyMore
	}}
	d := NewDiscovery(st, c, func() time.Time { return now })

	days, err := d.DailyHistory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 2 || days[0].HistoryName != "opaque" || days[1].Date != "20261222" {
		t.Fatalf("history days: %+v", days)
	}
	if c.endpoints[0].Path != "/everyday/api/v1/get_history" {
		t.Fatalf("history endpoint: %+v", c.endpoints[0])
	}

	// 第二次命中缓存，不再发请求。
	if _, err := d.DailyHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("history should be cached, requests=%d", len(c.endpoints))
	}

	songs, err := d.DailyHistorySongs(context.Background(), "opaque", "20261221")
	if err != nil || len(songs) != 1 || songs[0].Title != "历史一首" {
		t.Fatalf("history songs: %+v %v", songs, err)
	}
	ep := c.endpoints[1]
	if ep.Params["mode"] != "song" || ep.Params["date"] != "20261221" || ep.Params["history_name"] != "opaque" {
		t.Fatalf("history song params: %+v", ep.Params)
	}

	more, err := d.DailyMore(context.Background())
	if err != nil || len(more) != 1 || more[0].Title != "追加一首" {
		t.Fatalf("more: %+v %v", more, err)
	}
	if c.endpoints[2].Path != "/everyday/api/v1/more" {
		t.Fatalf("more endpoint: %+v", c.endpoints[2])
	}
}
