package services

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"probe/apierr"
)

const artistDetailJSON = `{"status":1,"error_code":0,"data":{
	"author_id":"5","author_name":"测试歌手",
	"sizable_avatar":"https://img/{size}/avatar.jpg","birthday":"1990-01-01",
	"fansnums":1000,"album_count":3,"mv_count":2,"is_publish":1,
	"long_intro":[{"content":"第一段"},{"content":"第二段"}]
}}`

const artistSongsJSON = `{"status":1,"error_code":0,"data":{"total":2,"songs":[
	{"album_audio_id":"2001","audio_name":"歌曲一","album_id":"77",
	 "authors":[{"author_id":5,"author_name":"测试歌手"}],
	 "audio_info":{"hash":"A1","timelength":180000},
	 "album_info":{"album_name":"专辑","cover":"https://img/{size}/a.jpg"},
	 "privilege_download":{"privilege":8}},
	{"album_audio_id":"2002","audio_name":"歌曲二","album_id":"77",
	 "authors":[{"author_id":5,"author_name":"测试歌手"}],
	 "audio_info":{"hash":"A2","timelength":200000},
	 "album_info":{"album_name":"专辑","cover":"https://img/{size}/a.jpg"},
	 "privilege_download":{"privilege":8}}
]}}`

const artistAlbumsJSON = `{"status":1,"error_code":0,"total":2,"data":[
	{"album_id":77,"album_name":"专辑一","author_name":"测试歌手",
	 "authors":[{"author_id":5,"author_name":"测试歌手"}],
	 "sizable_cover":"https://img/{size}/a.jpg","publish_date":"2026-01-02"},
	{"album_id":78,"album_name":"专辑二","author_name":"测试歌手",
	 "authors":[{"author_id":5,"author_name":"测试歌手"}],
	 "sizable_cover":"https://img/{size}/b.jpg","publish_date":"2026-02-03"}
]}`

func TestArtistDetail(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(artistDetailJSON)}}
	s := NewArtist(st, c)

	detail, err := s.Detail(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if detail == nil || detail.Name != "测试歌手" || detail.ID == nil || *detail.ID != 5 {
		t.Fatalf("歌手详情不符: %+v", detail)
	}
	if detail.Description != "第一段\n\n第二段" {
		t.Fatalf("简介拼接不符: %q", detail.Description)
	}
	ep := c.endpoints[0]
	if ep.Path != "/kmr/v3/author" || ep.Method != "POST" || ep.Router != "openapi.kugou.com" {
		t.Fatalf("歌手详情端点不符: %+v", ep)
	}
}

func TestArtistDetailEmptyDataReturnsNil(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":null}`)}}
	s := NewArtist(st, c)

	detail, err := s.Detail(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if detail != nil {
		t.Fatalf("空 data 应返回 nil，实际 %+v", detail)
	}
}

func TestArtistSongsMapsToSearchSong(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(artistSongsJSON)}}
	s := NewArtist(st, c)

	page, err := s.Songs(context.Background(), 5, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if page == nil || len(page.Items) != 2 || page.Items[0].ID != "2001" ||
		page.Items[0].Title != "歌曲一" || page.Items[0].Hash != "A1" {
		t.Fatalf("歌曲映射不符: %+v", page)
	}
	if page.Items[0].Metadata.Rights == nil {
		t.Fatal("metadata 应随歌曲映射")
	}
	if page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 100 ||
		page.Total == nil || *page.Total != 2 {
		t.Fatalf("分页信息不符: %+v", page)
	}
	ep := c.endpoints[0]
	if ep.Path != "/openapi/kmr/v2/audio_group/author" || ep.Method != "GET" {
		t.Fatalf("歌手歌曲端点不符: %+v", ep)
	}
	// 不传 Sort：api 层按上游缺省 "new" 映射为 sort=2。
	if ep.Params["sort"] != "2" || ep.Params["author_id"] != "5" {
		t.Fatalf("歌曲参数不符: %+v", ep.Params)
	}
}

func TestArtistSongsNormalizesPage(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(artistSongsJSON)}}
	s := NewArtist(st, c)

	// page=0 → 1；pageSize=0 → 100（上游 artist_audios_new.rs:192）。
	page, err := s.Songs(context.Background(), 5, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 100 {
		t.Fatalf("零值应归一化为 1/100，实际 %+v", page)
	}
	if c.endpoints[0].Params["page"] != "1" || c.endpoints[0].Params["pagesize"] != "100" {
		t.Fatalf("零值请求参数不符: %+v", c.endpoints[0].Params)
	}

	// pageSize 超上限 → 100。
	c2 := &fakeClient{responses: [][]byte{[]byte(artistSongsJSON)}}
	s2 := NewArtist(st, c2)
	page, err = s2.Songs(context.Background(), 5, 2, 999)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page == nil || *page.Page != 2 || page.PageSize == nil || *page.PageSize != 100 {
		t.Fatalf("超上限应夹到 100，实际 %+v", page)
	}
	if c2.endpoints[0].Params["page"] != "2" || c2.endpoints[0].Params["pagesize"] != "100" {
		t.Fatalf("超上限请求参数不符: %+v", c2.endpoints[0].Params)
	}
}

func TestArtistAlbums(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(artistAlbumsJSON)}}
	s := NewArtist(st, c)

	page, err := s.Albums(context.Background(), 5, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if page == nil || len(page.Items) != 2 || page.Items[0].Title != "专辑一" ||
		page.Items[0].ID == nil || *page.Items[0].ID != 77 {
		t.Fatalf("专辑列表不符: %+v", page)
	}
	if page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 30 ||
		page.Total == nil || *page.Total != 2 {
		t.Fatalf("分页信息不符: %+v", page)
	}
	ep := c.endpoints[0]
	if ep.Path != "/kmr/v1/author/albums" || ep.Method != "POST" {
		t.Fatalf("歌手专辑端点不符: %+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("请求体不是合法 JSON: %v", err)
	}
	// 不传 Sort：api 层按上游缺省 "hot" 映射为 sort=3。
	if body["author_id"] != float64(5) || body["page"] != float64(1) ||
		body["pagesize"] != float64(30) || body["sort"] != float64(3) {
		t.Fatalf("专辑请求体不符: %v", body)
	}
}

func TestArtistAlbumsNormalizesPage(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(artistAlbumsJSON)}}
	s := NewArtist(st, c)

	// page=0 → 1；pageSize=0 → 30（上游 artist_albums.rs:57）。
	page, err := s.Albums(context.Background(), 5, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 30 {
		t.Fatalf("零值应归一化为 1/30，实际 %+v", page)
	}

	c2 := &fakeClient{responses: [][]byte{[]byte(artistAlbumsJSON)}}
	s2 := NewArtist(st, c2)
	page, err = s2.Albums(context.Background(), 5, 4, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page == nil || *page.Page != 4 || page.PageSize == nil || *page.PageSize != 100 {
		t.Fatalf("超上限应夹到 100，实际 %+v", page)
	}
	var body map[string]any
	if err := json.Unmarshal(c2.endpoints[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["page"] != float64(4) || body["pagesize"] != float64(100) {
		t.Fatalf("超上限请求体不符: %v", body)
	}
}

func TestArtistEmptyResults(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"total":0,"songs":[]}}`),
		[]byte(`{"status":1,"error_code":0,"total":0,"data":[]}`),
	}}
	s := NewArtist(st, c)

	songPage, err := s.Songs(context.Background(), 5, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if songPage.Items == nil || len(songPage.Items) != 0 ||
		songPage.Total == nil || *songPage.Total != 0 {
		t.Fatalf("空歌曲结果不符: %+v", songPage)
	}
	albumPage, err := s.Albums(context.Background(), 5, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if albumPage.Items == nil || len(albumPage.Items) != 0 ||
		albumPage.Total == nil || *albumPage.Total != 0 {
		t.Fatalf("空专辑结果不符: %+v", albumPage)
	}
}

func TestArtistEndpointErrorPassesThrough(t *testing.T) {
	st := openStore(t)
	sentinel := errors.New("transport failed")
	c := &fakeClient{err: sentinel}
	s := NewArtist(st, c)

	if _, err := s.Detail(context.Background(), 5); !errors.Is(err, sentinel) {
		t.Fatalf("详情错误应透传，实际 %v", err)
	}
	if _, err := s.Songs(context.Background(), 5, 1, 100); !errors.Is(err, sentinel) {
		t.Fatalf("歌曲错误应透传，实际 %v", err)
	}
	if _, err := s.Albums(context.Background(), 5, 1, 30); !errors.Is(err, sentinel) {
		t.Fatalf("专辑错误应透传，实际 %v", err)
	}
}

func TestArtistBusinessErrorPassesThrough(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":0,"error_code":31000,"data":null}`),
		[]byte(`{"status":0,"error_code":31001,"data":{"songs":[]}}`),
		[]byte(`{"status":0,"error_code":31002,"data":[]}`),
	}}
	s := NewArtist(st, c)

	_, err := s.Detail(context.Background(), 5)
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindBusiness {
		t.Fatalf("详情应透传业务错误，实际 %v", err)
	}
	if _, err := s.Songs(context.Background(), 5, 1, 100); err == nil {
		t.Fatal("歌曲业务失败应报错")
	}
	if _, err := s.Albums(context.Background(), 5, 1, 30); err == nil {
		t.Fatal("专辑业务失败应报错")
	}
}

func TestArtistIDZeroSkipsRequest(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(artistDetailJSON)}}
	s := NewArtist(st, c)

	if _, err := s.Detail(context.Background(), 0); err == nil {
		t.Fatal("ID=0 应报错")
	}
	if _, err := s.Songs(context.Background(), 0, 1, 100); err == nil {
		t.Fatal("ID=0 应报错")
	}
	if _, err := s.Albums(context.Background(), 0, 1, 30); err == nil {
		t.Fatal("ID=0 应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("ID=0 不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestArtistReady(t *testing.T) {
	c := &fakeClient{}
	if _, err := NewArtist(nil, c).Detail(context.Background(), 1); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := openStore(t)
	if _, err := NewArtist(st, nil).Detail(context.Background(), 1); err == nil {
		t.Fatal("缺客户端应报错")
	}
	if _, err := NewArtist(st, nil).Songs(context.Background(), 1, 1, 100); err == nil {
		t.Fatal("缺客户端时歌曲应报错")
	}
	if _, err := NewArtist(st, nil).Albums(context.Background(), 1, 1, 30); err == nil {
		t.Fatal("缺客户端时专辑应报错")
	}
}
