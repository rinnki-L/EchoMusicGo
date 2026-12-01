package services

// 歌曲资料（krm_audio + song_ranking）编排测试。

import (
	"context"
	"testing"

	"probe/apierr"
)

const songFactsJSON = `{"status":1,"error_code":0,"data":[
	{"__status":1,
	 "base":{"album_audio_id":"32100650","album_id":"77","songname":"晴天",
	         "album_name":"叶惠美","language":"国语","publish_date":"2003-07-31"},
	 "album_info":{"album_name":"叶惠美","cover":"https://img.example/{size}/a.jpg",
	               "publish_date":"2003-07-30"},
	 "authors":[{"base":{"author_id":5,"author_name":"周杰伦","avatar":"","is_publish":1}}],
	 "extra":{"composer":"周杰伦","lyrics":"徐若瑄","bpm":72,"bpm_type":"slow","bpm_desc":"慢速"}}
]}`

const songRankingJSON = `{"status":1,"errcode":0,"data":{
	"album_audio_id":32100650,"platform_num":2,"platform_total":10,
	"title1":"","title2":"",
	"info":[{"platform":1,"ranking_num":3,"ranking_times":10,
	         "platform_name":"占榜","platform_logo":"","last_time":"2024-01-01"}]
}}`

func TestSongInfoMergesFactsAndRanking(t *testing.T) {
	st := openStore(t) // 该端点匿名可用
	c := &fakeClient{responses: [][]byte{[]byte(songFactsJSON), []byte(songRankingJSON)}}
	info, err := NewSongInfo(st, c).Lookup(context.Background(), 32100650)
	if err != nil {
		t.Fatal(err)
	}
	if info.Facts == nil {
		t.Fatal("资料区应有数据")
	}
	fact := info.Facts
	if fact.Title != "晴天" || fact.AlbumTitle != "叶惠美" {
		t.Fatalf("标题/专辑不符: %+v", fact)
	}
	if len(fact.Artists) != 1 || fact.Artists[0] != "周杰伦" {
		t.Fatalf("歌手不符: %+v", fact.Artists)
	}
	if fact.Language != "国语" || fact.Lyricist != "徐若瑄" || fact.Composer != "周杰伦" {
		t.Fatalf("词曲/语言不符: %+v", fact)
	}
	if fact.BPM == nil || *fact.BPM != 72 || fact.TempoDescription != "慢速" {
		t.Fatalf("BPM 不符: %+v", fact)
	}
	if fact.PublishedAt != "2003-07-31" || fact.AlbumPublishedAt != "2003-07-30" {
		t.Fatalf("发行日期不符: %+v", fact)
	}

	if info.Ranking == nil || len(info.Ranking.Entries) != 1 {
		t.Fatalf("上榜记录不符: %+v", info.Ranking)
	}
	entry := info.Ranking.Entries[0]
	if entry.PlatformName != "占榜" || entry.Position == nil || *entry.Position != 3 ||
		entry.Times == nil || *entry.Times != 10 || entry.LastTime != "2024-01-01" {
		t.Fatalf("上榜条目不符: %+v", entry)
	}

	if c.endpoints[0].Path != "/kmr/v2/audio" || c.endpoints[1].Path != "/grow/v1/song_ranking/play_page/ranking_info" {
		t.Fatalf("端点路径不符: %+v", c.endpoints)
	}
}

func TestSongInfoPartialFailure(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":0,"error_code":500,"error_msg":"boom","data":null}`),
		[]byte(songRankingJSON),
	}}
	info, err := NewSongInfo(st, c).Lookup(context.Background(), 32100650)
	if err != nil {
		t.Fatalf("单区失败不应整体报错: %v", err)
	}
	if info.Facts != nil {
		t.Fatalf("资料失败时不应有资料: %+v", info.Facts)
	}
	if info.Ranking == nil || len(info.Failures) != 1 {
		t.Fatalf("上榜区应照常返回并记录失败: %+v %v", info.Ranking, info.Failures)
	}
}

func TestSongInfoAllFailureAndInvalidID(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":0,"error_code":500,"error_msg":"boom","data":null}`),
		[]byte(`{"status":0,"errcode":500,"data":null}`),
	}}
	if _, err := NewSongInfo(st, c).Lookup(context.Background(), 32100650); err == nil {
		t.Fatal("两区全失败应报错")
	}

	_, err := NewSongInfo(st, &fakeClient{}).Lookup(context.Background(), 0)
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("album_audio_id=0 应为 input 错误，实际 %T %v", err, err)
	}
}

func TestSongFactsPrefersMatchingID(t *testing.T) {
	st := openStore(t)
	// 服务端返回两条时取与请求 ID 一致的那条。
	raw := `{"status":1,"error_code":0,"data":[
		{"__status":1,"base":{"album_audio_id":"1","songname":"别的歌"}},
		{"__status":1,"base":{"album_audio_id":"2","songname":"目标歌"}}
	]}`
	c := &fakeClient{responses: [][]byte{[]byte(raw), []byte(songRankingJSON)}}
	info, err := NewSongInfo(st, c).Lookup(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if info.Facts == nil || info.Facts.Title != "目标歌" {
		t.Fatalf("应挑出 ID 匹配的记录: %+v", info.Facts)
	}
}
