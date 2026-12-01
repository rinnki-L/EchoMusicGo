package services

// 发现页补充区块（home_discover / everyday_style_recommend / top_ip /
// rank_top 合并）的表驱动测试。HTTP 全部走 fakeClient，不发真网请求。

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"probe/api/rankcatalog"
	"probe/apiutil"
)

// routeClient 按请求路径路由响应，供一个测试里调多个端点时使用。
type routeClient struct {
	responses map[string][]byte
	errs      map[string]error
	endpoints []apiutil.Endpoint
}

func (r *routeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	r.endpoints = append(r.endpoints, ep)
	if err, ok := r.errs[ep.Path]; ok && err != nil {
		return nil, err
	}
	raw, ok := r.responses[ep.Path]
	if !ok {
		return nil, errors.New("unexpected endpoint " + ep.Path)
	}
	return raw, nil
}

const homeDiscoverJSON = `{"status":1,"errcode":0,"data":{"items":[
	{"item_type":"song","item_id":"i1","song_info":{
		"mixsongid":"11","songname":"推荐一","author_name":"甲","album_audio_id":11,
		"album_name":"专辑","album_cover":"http://img/{size}/c.jpg","timelength_128":100}},
	{"item_type":"album","item_id":"i2"},
	{"item_type":"song","item_id":"i3","song_info":{
		"mixsongid":"11","songname":"重复 ID","author_name":"乙","album_audio_id":11}},
	{"item_type":"song","item_id":"i4","song_info":{"songname":"没有 ID"}}
]}}`

const styleJSON = `{"status":1,"error_code":0,"data":{
	"song_list":[
		{"album_audio_id":"31","songname":"风格一","singerinfo":[{"id":"1","name":"甲"}],"time_length":100},
		{"album_audio_id":"31","songname":"重复"},
		{"album_audio_id":"","songname":"没有 ID"}
	],
	"tag_info":[
		{"name":"流派","child":[
			{"id":"1","name":"摇滚","default":1},
			{"id":"2","name":"流行","default":0}
		]},
		{"name":"心情","child":[{"id":"3","name":"开心"}]}
	]}}`

const topIPJSON = `{"status":1,"error_code":0,"data":{"list":[
	{"type":1,"title":"编辑精选一","sizable_image_url":"http://img/{size}/a.jpg",
	 "extra":{"global_collection_id":"g-1","specialid":5,"suid":9,"play_count":123}},
	{"type":2,"title":"不是歌单","extra":{}}
]}}`

func TestDiscoveryHomeRecommendationsDedupesAndDropsEmptyID(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(homeDiscoverJSON)}}
	d := NewDiscovery(st, c, nil)

	songs, err := d.HomeRecommendations(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	// 非 song item、重复 ID、空 ID 都被丢掉，只留「推荐一」。
	if len(songs) != 1 || songs[0].ID != "11" || songs[0].Title != "推荐一" {
		t.Fatalf("推荐不符: %+v", songs)
	}
	if songs[0].CoverURL != "http://img/240/c.jpg" {
		t.Errorf("封面尺寸替换不符: %q", songs[0].CoverURL)
	}
	ep := c.endpoints[0]
	if ep.Path != "/homediscoverrec/v1/client/home_discover_rec" || ep.Method != "POST" {
		t.Fatalf("端点不符: %+v", ep)
	}
	// pageSize=0 → 上游默认 4（DiscoveryService.cpp:406）。
	if !strings.Contains(string(ep.Body), `"pagesize":4`) {
		t.Errorf("默认 pagesize 应为 4: %s", ep.Body)
	}
}

func TestDiscoveryHomeRecommendationsUsesPageSize(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"errcode":0,"data":{"items":[]}}`)}}
	d := NewDiscovery(st, c, nil)

	songs, err := d.HomeRecommendations(context.Background(), 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 0 {
		t.Fatalf("空响应应为空列表: %+v", songs)
	}
	if !strings.Contains(string(c.endpoints[0].Body), `"pagesize":12`) {
		t.Errorf("pageSize 未透传: %s", c.endpoints[0].Body)
	}
	// 身份 userid 随 body 下发（匿名即 0）。
	if !strings.Contains(string(c.endpoints[0].Body), `"userid":0`) {
		t.Errorf("body 缺 userid: %s", c.endpoints[0].Body)
	}
}

func TestDiscoveryHomeRecommendationsError(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{err: errors.New("boom")}
	d := NewDiscovery(st, c, nil)
	if _, err := d.HomeRecommendations(context.Background(), 4); err == nil {
		t.Fatal("传输失败应报错")
	}
}

func TestDiscoveryStyleRecommendationsGroupsAndTags(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(styleJSON), []byte(styleJSON)}}
	d := NewDiscovery(st, c, nil)

	page, err := d.StyleRecommendations(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if page == nil || len(page.Songs) != 1 || page.Songs[0].ID != "31" || page.Songs[0].Title != "风格一" {
		t.Fatalf("风格歌曲不符: %+v", page)
	}
	if len(page.Groups) != 2 || page.Groups[0].Name != "流派" || len(page.Groups[0].Tags) != 2 {
		t.Fatalf("标签分组不符: %+v", page.Groups)
	}
	first := page.Groups[0].Tags[0]
	if first.ID != "1" || first.Name != "摇滚" || !first.Default {
		t.Errorf("default=1 应映射为 Default: %+v", first)
	}
	if page.Groups[0].Tags[1].Default {
		t.Errorf("default=0 不应是默认项: %+v", page.Groups[0].Tags[1])
	}
	if page.Groups[1].Tags[0].Default {
		t.Errorf("缺 default 字段应按未选中处理: %+v", page.Groups[1].Tags[0])
	}
	if ep := c.endpoints[0]; ep.Path != "/everydayrec.service/everyday_style_recommend" ||
		ep.Params["tagids"] != "" || string(ep.Body) != `{}` {
		t.Fatalf("首次请求（无标签）端点不符: %+v", ep)
	}

	// 选中标签后重拉：tagids 逗号连接、顺序不变。
	if _, err := d.StyleRecommendations(context.Background(), []string{"1", "3"}); err != nil {
		t.Fatal(err)
	}
	if got := c.endpoints[1].Params["tagids"]; got != "1,3" {
		t.Fatalf("tagids=%q, want \"1,3\"", got)
	}
	// 不做缓存：同一标签组合再次请求会真的发出去（标签切换要求新内容）。
	if _, err := d.StyleRecommendations(context.Background(), []string{"1", "3"}); err == nil {
		t.Fatalf("fakeClient 只给了 2 份响应，第三次应因缺响应报错（说明未命中缓存）")
	}
}

func TestDiscoveryStyleRecommendationsRejectsBadTag(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(styleJSON)}}
	d := NewDiscovery(st, c, nil)
	if _, err := d.StyleRecommendations(context.Background(), []string{"bad tag"}); err == nil {
		t.Fatal("非法标签应由 api 层报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("非法标签不应发请求，实际 %d", len(c.endpoints))
	}
}

func TestDiscoveryEditorPlaylistsCache(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &fakeClient{responses: [][]byte{[]byte(topIPJSON), []byte(topIPJSON)}}
	d := NewDiscovery(st, c, func() time.Time { return now })

	cards, err := d.EditorPlaylists(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 || cards[0].ID != "g-1" || cards[0].Title != "编辑精选一" {
		t.Fatalf("编辑精选不符: %+v", cards)
	}
	if cards[0].CoverURL != "http://img/240/a.jpg" || cards[0].Metadata.PlayCount == nil ||
		*cards[0].Metadata.PlayCount != 123 {
		t.Errorf("卡片元数据不符: %+v", cards[0])
	}
	ep := c.endpoints[0]
	if ep.Path != "/v1/daily_recommend" || ep.Router != "musicadservice.kugou.com" {
		t.Fatalf("端点不符: %+v", ep)
	}

	// TTL 内命中缓存，且改返回值不污染缓存。
	cards[0].Title = "被改过"
	again, err := d.EditorPlaylists(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("TTL 内应命中缓存，实际请求 %d 次", len(c.endpoints))
	}
	if again[0].Title != "编辑精选一" {
		t.Fatalf("缓存被调用方污染: %q", again[0].Title)
	}

	now = now.Add(defaultDiscoveryTTL + time.Second)
	if _, err := d.EditorPlaylists(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("TTL 过期后应重新请求，实际 %d 次", len(c.endpoints))
	}
}

const rankTopJSON = `{"status":1,"errcode":0,"data":{"list":[
	{"rankid":2,"rankname":"新歌榜"},
	{"rankid":1,"rankname":""},
	{"rankid":2,"rankname":"重复的新歌榜"}
]}}`

const rankListFullJSON = `{"status":1,"errcode":0,"data":{"info":[
	{"rankid":1,"rankname":"飙升榜","imgurl":"http://img/{size}/r.jpg","intro":"说明",
	 "update_frequency":"每天","ranktype":2,"rank_id_publish_date":"2026-11-30"},
	{"rankid":3,"rankname":"目录独有榜"}
]}}`

func TestDiscoveryMergedRanksOrderAndFill(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &routeClient{responses: map[string][]byte{
		"/ocean/v6/rank/list":                      []byte(rankListFullJSON),
		"/mobileservice/api/v5/rank/rec_rank_list": []byte(rankTopJSON),
	}}
	d := NewDiscovery(st, c, func() time.Time { return now })

	ranks, err := d.MergedRanks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// 顺序 = rank_top（2, 1），重复项丢弃；再用目录补齐 1 的字段；最后追加目录独有 3。
	if len(ranks) != 3 {
		t.Fatalf("合并后 %d 条，want 3: %+v", len(ranks), ranks)
	}
	if ranks[0].ID == nil || *ranks[0].ID != 2 || ranks[0].Title != "新歌榜" {
		t.Errorf("第 1 条应为推荐的新歌榜: %+v", ranks[0])
	}
	if ranks[1].ID == nil || *ranks[1].ID != 1 || ranks[1].Title != "飙升榜" ||
		ranks[1].Description != "说明" || ranks[1].UpdateFrequency != "每天" {
		t.Errorf("推荐条目的空字段应由目录补齐: %+v", ranks[1])
	}
	if ranks[1].PublishedAt == nil || *ranks[1].PublishedAt != "2026-11-30" {
		t.Errorf("published_at 应取目录值: %+v", ranks[1].PublishedAt)
	}
	if ranks[2].ID == nil || *ranks[2].ID != 3 || ranks[2].Title != "目录独有榜" {
		t.Errorf("目录余量应追加在末尾: %+v", ranks[2])
	}

	// 命中缓存。
	if _, err := d.MergedRanks(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("TTL 内应命中缓存，实际请求 %d 次", len(c.endpoints))
	}

	// 改返回值不污染缓存。
	ranks[0].Title = "被改过"
	again, err := d.MergedRanks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if again[0].Title != "新歌榜" {
		t.Fatalf("缓存被调用方污染: %q", again[0].Title)
	}
}

func TestDiscoveryMergedRanksFallsBackToCatalog(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &routeClient{
		responses: map[string][]byte{
			"/ocean/v6/rank/list": []byte(rankListFullJSON),
			// 推荐榜失败：上游 failed() 仍让目录可用。
		},
		errs: map[string]error{
			"/mobileservice/api/v5/rank/rec_rank_list": errors.New("timeout"),
		},
	}
	d := NewDiscovery(st, c, func() time.Time { return now })

	ranks, err := d.MergedRanks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ranks) != 2 || ranks[0].Title != "飙升榜" || ranks[1].Title != "目录独有榜" {
		t.Fatalf("推荐榜失败应退回目录: %+v", ranks)
	}

	// 失败结果不缓存：下一次会再试推荐榜。
	if _, err := d.MergedRanks(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 4 {
		t.Fatalf("降级结果不应缓存，实际请求 %d 次", len(c.endpoints))
	}
}

func TestDiscoveryMergedRanksCatalogError(t *testing.T) {
	st := openStore(t)
	c := &routeClient{
		responses: map[string][]byte{},
		errs:      map[string]error{"/ocean/v6/rank/list": errors.New("boom")},
	}
	d := NewDiscovery(st, c, nil)
	if _, err := d.MergedRanks(context.Background()); err == nil {
		t.Fatal("目录失败应向上报错")
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("目录失败后不应再请求推荐榜，实际 %d 次", len(c.endpoints))
	}
}

func TestMergeRanksKeepsIDlessEntries(t *testing.T) {
	id := func(v uint64) *uint64 { return &v }
	top := []rankcatalog.Rank{
		{Title: "没有 ID 的推荐"},
		{ID: id(2), Title: "新歌榜"},
	}
	catalog := []rankcatalog.Rank{
		{ID: id(2), Title: "目录新歌榜", UpdateFrequency: "每天"},
		{Title: "没有 ID 的目录"},
	}
	got := mergeRanks(top, catalog)
	if len(got) != 3 {
		t.Fatalf("len=%d, want 3（目录里同 ID 的条目被推荐条目吸收）: %+v", len(got), got)
	}
	// 没有 ID 的条目按原样保留、不参与去重（上游只在 id.isDouble() 时去重）。
	if got[0].Title != "没有 ID 的推荐" || got[0].ID != nil {
		t.Errorf("无 ID 推荐条目被改动: %+v", got[0])
	}
	// 推荐条目已有的标题不被目录覆盖，空字段补上。
	if got[1].Title != "新歌榜" || got[1].UpdateFrequency != "每天" {
		t.Errorf("合并结果不符: %+v", got[1])
	}
	if got[2].Title != "没有 ID 的目录" || got[2].ID != nil {
		t.Errorf("无 ID 目录条目应追加在末尾: %+v", got[2])
	}

	// 空输入不 panic、返回空切片。
	if out := mergeRanks(nil, nil); len(out) != 0 {
		t.Fatalf("空输入应返回空: %+v", out)
	}
}
