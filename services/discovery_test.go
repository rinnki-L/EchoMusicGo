package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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

const rankAudioJSON = `{"status":1,"error_code":0,"data":{"total":2,"songlist":[
	{"album_audio_id":"123","album_id":"ALB","songname":"榜首曲",
	 "authors":[{"author_id":5,"author_name":"歌手"}],
	 "audio_info":{"hash_128":"H128","duration_128":"156000"},"album_info":{"album_name":"专辑"}},
	{"album_audio_id":"456","album_id":"ALB2","songname":"榜次曲",
	 "authors":[{"author_id":6,"author_name":"另一位"}],
	 "audio_info":{"hash_128":"H456","duration_128":"96000"},"album_info":{"album_name":"专辑二"}}
]}}`

func TestDiscoveryRankSongs(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(rankAudioJSON)}}
	d := NewDiscovery(st, c, nil)

	songs, err := d.RankSongs(context.Background(), 8888)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 {
		t.Fatalf("曲目数=%d, want 2", len(songs))
	}
	if songs[0].ID != "123" || songs[0].Title != "榜首曲" || songs[1].Title != "榜次曲" {
		t.Fatalf("榜单曲目映射不符: %+v", songs)
	}
	if songs[0].DurationMS == nil || *songs[0].DurationMS != 156000 {
		t.Fatalf("duration=%v，应精确解码数字字符串", songs[0].DurationMS)
	}
	if len(songs[0].Artists) != 1 || songs[0].Artists[0].Name != "歌手" {
		t.Fatalf("歌手映射不符: %+v", songs[0].Artists)
	}
	if ep := c.endpoints[0]; ep.Path != "/openapi/kmr/v2/rank/audio" ||
		ep.Headers["kg-tid"] != "369" {
		t.Fatalf("榜单曲目端点不符: %+v", ep)
	}
	// 榜单只有一次请求（上游 body 固定 page=1/pagesize=100，无分页入参）。
	if len(c.endpoints) != 1 {
		t.Fatalf("榜单应只请求一次，实际 %d 次", len(c.endpoints))
	}
}

func TestDiscoveryRankSongsErrors(t *testing.T) {
	st := openStore(t)

	// 端点业务失败：原样上抛，不当成空结果。
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":0,"error_code":20010,"data":{}}`)}}
	d := NewDiscovery(st, c, nil)
	if _, err := d.RankSongs(context.Background(), 1); err == nil {
		t.Fatal("业务失败应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindBusiness {
		t.Fatalf("应为 business 错误，实际 %v", err)
	}

	// 传输失败。
	c = &fakeClient{err: errors.New("connection reset")}
	d = NewDiscovery(st, c, nil)
	if _, err := d.RankSongs(context.Background(), 1); err == nil {
		t.Fatal("传输失败应报错")
	}

	// 空结果：成功但 0 首。
	c = &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{"total":0,"songlist":[]}}`)}}
	d = NewDiscovery(st, c, nil)
	songs, err := d.RankSongs(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 0 {
		t.Fatalf("空榜单应返回 0 首，实际 %d", len(songs))
	}

	// rank_id=0 由 api 层拒绝，不发请求。
	c = &fakeClient{}
	d = NewDiscovery(st, c, nil)
	if _, err := d.RankSongs(context.Background(), 0); err == nil {
		t.Fatal("rank_id=0 应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("非法 rank_id 不应发请求，实际 %d 次", len(c.endpoints))
	}
}

const playlistDetailJSON = `{"status":1,"error_code":0,"data":[
	{"global_collection_id":"collection_3_1_2_0","specialid":6409645,"name":"推荐歌单",
	 "intro":"简介","pic":"http://img/{size}/p.jpg","list_create_userid":900,
	 "list_create_listid":12,"list_create_username":"作者","count":2,"list_ver":7,
	 "list_create_gid":"collection_creator","source":1}
]}`

const publicTracksJSON = `{"status":1,"error_code":0,"data":{"count":2,"songs":[
	{"mixsongid":"321","hash":"h1","name":"周杰伦 - 以父之名.mp3","timelen":342047,
	 "album_id":"2603117","albuminfo":{"id":7,"name":"叶惠美"},
	 "singerinfo":[{"id":3520,"name":"周杰伦"}],"privilege":10},
	{"mixsongid":"654","hash":"h2","name":"第二首","timelen":1000,
	 "album_id":"2603117","albuminfo":{"id":7,"name":"叶惠美"},
	 "singerinfo":[{"id":3520,"name":"周杰伦"}]}
]}}`

func TestDiscoveryPublicPlaylistTracksTwoHop(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(playlistDetailJSON), []byte(publicTracksJSON)}}
	d := NewDiscovery(st, c, nil)

	songs, err := d.PublicPlaylistTracks(context.Background(), " collection_3_1_2_0 ")
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 || songs[0].Title != "以父之名" || songs[1].Title != "第二首" {
		t.Fatalf("公开歌单曲目映射不符: %+v", songs)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("应两跳（详情 + 曲目），实际 %d 次", len(c.endpoints))
	}
	// 第一跳：playlist_detail，global_ids 里是卡片 ID。
	detail := c.endpoints[0]
	if detail.Path != "/v3/get_list_info" || detail.Router != "pubsongs.kugou.com" {
		t.Fatalf("详情端点不符: %+v", detail)
	}
	if !strings.Contains(string(detail.Body), "collection_3_1_2_0") {
		t.Fatalf("详情 body 未带卡片 ID: %s", detail.Body)
	}
	// 第二跳：playlist_track_all，用 creator_global_id（上游优先），不是卡片 ID。
	tracks := c.endpoints[1]
	if tracks.Path != "/pubsongs/v2/get_other_list_file_nofilt" || tracks.Method != "GET" {
		t.Fatalf("曲目端点不符: %+v", tracks)
	}
	if tracks.Params["global_collection_id"] != "collection_creator" {
		t.Fatalf("应优先 creator_global_id，实际 %q", tracks.Params["global_collection_id"])
	}
	if tracks.Params["pagesize"] != "200" || tracks.Params["begin_idx"] != "0" {
		t.Fatalf("分页参数不符: %+v", tracks.Params)
	}
}

func TestDiscoveryPublicPlaylistTracksFallsBackToGlobalID(t *testing.T) {
	st := openStore(t)
	// creator_global_id 缺失 → 回落到详情里的 global_id。
	detail := strings.Replace(playlistDetailJSON,
		`"list_create_gid":"collection_creator",`, "", 1)
	c := &fakeClient{responses: [][]byte{[]byte(detail), []byte(publicTracksJSON)}}
	d := NewDiscovery(st, c, nil)

	if _, err := d.PublicPlaylistTracks(context.Background(), "collection_3_1_2_0"); err != nil {
		t.Fatal(err)
	}
	if got := c.endpoints[1].Params["global_collection_id"]; got != "collection_3_1_2_0" {
		t.Fatalf("应回落到 global_id，实际 %q", got)
	}
}

func TestDiscoveryPublicPlaylistTracksOwnAccountPlaylist(t *testing.T) {
	st := loggedInStore(t) // UserID=900001
	// list_create_userid 等于当前账号 → 提示去「我的」，不打公开端点。
	detail := strings.Replace(playlistDetailJSON,
		`"list_create_userid":900,`, `"list_create_userid":900001,`, 1)
	c := &fakeClient{responses: [][]byte{[]byte(detail)}}
	d := NewDiscovery(st, c, nil)

	_, err := d.PublicPlaylistTracks(context.Background(), "collection_3_1_2_0")
	if err == nil {
		t.Fatal("账号自己的歌单应报可执行错误")
	}
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindInput {
		t.Fatalf("应为 input 错误，实际 %v", err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("不应继续请求公开曲目端点，实际 %d 次", len(c.endpoints))
	}
}

func TestDiscoveryPublicPlaylistTracksEmptyDetail(t *testing.T) {
	st := openStore(t)
	// 详情返回空数组：上游 data=={} → 空 vec，这里报「未找到此歌单」。
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{}}`)}}
	d := NewDiscovery(st, c, nil)
	if _, err := d.PublicPlaylistTracks(context.Background(), "gid"); err == nil {
		t.Fatal("空详情应报错")
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("空详情不应继续请求曲目，实际 %d 次", len(c.endpoints))
	}
}

func TestDiscoveryPublicPlaylistTracksPaging(t *testing.T) {
	st := openStore(t)
	// 第一页满 200 首但 total=201 → 继续第二页；第二页 1 首后累计达到 total。
	page1 := tracksPageJSON(t, 1, 200, 201)
	page2 := tracksPageJSON(t, 201, 1, 201)
	c := &fakeClient{responses: [][]byte{[]byte(playlistDetailJSON), page1, page2}}
	d := NewDiscovery(st, c, nil)

	songs, err := d.PublicPlaylistTracks(context.Background(), "gid")
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 201 {
		t.Fatalf("曲目数=%d, want 201", len(songs))
	}
	if len(c.endpoints) != 3 {
		t.Fatalf("应请求详情 + 两页曲目，实际 %d 次", len(c.endpoints))
	}
	if c.endpoints[2].Params["begin_idx"] != "200" {
		t.Fatalf("第二页 begin_idx=%q, want 200", c.endpoints[2].Params["begin_idx"])
	}
}

func TestDiscoveryPublicPlaylistTracksErrors(t *testing.T) {
	st := openStore(t)

	// 空 ID 由本层提前拒绝，不发请求。
	c := &fakeClient{}
	d := NewDiscovery(st, c, nil)
	if _, err := d.PublicPlaylistTracks(context.Background(), "   "); err == nil {
		t.Fatal("空 ID 应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindInput {
		t.Fatalf("应为 input 错误，实际 %v", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("空 ID 不应发请求，实际 %d 次", len(c.endpoints))
	}

	// 详情端点报错。
	c = &fakeClient{responses: [][]byte{[]byte(`{"status":0,"error_code":30203,"data":{}}`)}}
	d = NewDiscovery(st, c, nil)
	if _, err := d.PublicPlaylistTracks(context.Background(), "gid"); err == nil {
		t.Fatal("详情报错应上抛")
	}

	// 曲目端点报错（第二跳）。
	c = &fakeClient{responses: [][]byte{
		[]byte(playlistDetailJSON),
		[]byte(`{"status":0,"error_code":30203,"data":{}}`),
	}}
	d = NewDiscovery(st, c, nil)
	if _, err := d.PublicPlaylistTracks(context.Background(), "gid"); err == nil {
		t.Fatal("曲目端点报错应上抛")
	}

	// 空结果。
	c = &fakeClient{responses: [][]byte{
		[]byte(playlistDetailJSON),
		[]byte(`{"status":1,"error_code":0,"data":{"count":0,"songs":[]}}`),
	}}
	d = NewDiscovery(st, c, nil)
	songs, err := d.PublicPlaylistTracks(context.Background(), "gid")
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 0 {
		t.Fatalf("空歌单应返回 0 首，实际 %d", len(songs))
	}
}

// tracksPageJSON 构造一页公开歌单曲目响应；id 从 start 递增。
func tracksPageJSON(t *testing.T, start, n, total int) []byte {
	t.Helper()
	songs := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		songs = append(songs, map[string]any{
			"mixsongid": fmt.Sprintf("%d", start+i),
			"hash":      fmt.Sprintf("hash-%d", start+i),
			"name":      fmt.Sprintf("第 %d 首", start+i),
			"timelen":   1000,
			"singerinfo": []map[string]any{
				{"id": 1, "name": "歌手"},
			},
		})
	}
	b, err := json.Marshal(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"count": total, "songs": songs},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}
