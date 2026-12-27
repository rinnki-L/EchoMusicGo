package services

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"probe/apierr"
)

const albumDetailJSON = `{"status":1,"error_code":0,"data":[{
	"album_id":"77","album_name":"测试专辑",
	"authors":[{"author_id":"5","author_name":"歌手"}],
	"sizable_cover":"https://img/{size}/a.jpg","publish_date":"2026-01-02",
	"publish_company":"厂牌","intro":"简介","language":"国语","type":"录音室专辑",
	"heat":"123","quality":"1","exclusive":"1","is_publish":"1"
}]}`

const albumSongsJSON = `{"status":1,"error_code":0,"extra":{"disc_cnt":2},"data":{
	"total":3,
	"songs":[
		{"base":{"album_id":"77","album_audio_id":"1001","audio_name":"第一首"},
		 "audio_info":{"hash":"H1","duration":180000},
		 "album_info":{"album_name":"测试专辑","cover":"https://img/{size}/a.jpg"},
		 "authors":[{"author_id":5,"author_name":"歌手"}],
		 "copyright":{"privilege":8},"extend":{"disc":1,"sort":1}},
		{"base":{"album_id":"77","album_audio_id":"1002","audio_name":"第二首"},
		 "audio_info":{"hash":"H2","duration":200000},
		 "album_info":{"album_name":"测试专辑","cover":"https://img/{size}/a.jpg"},
		 "authors":[{"author_id":5,"author_name":"歌手"}],
		 "copyright":{"privilege":8},"extend":{"disc":1,"sort":2}}
	]}}`

func TestAlbumDetail(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(albumDetailJSON)}}
	s := NewAlbum(st, c)

	detail, err := s.Detail(context.Background(), 77)
	if err != nil {
		t.Fatal(err)
	}
	if detail == nil || detail.Title != "测试专辑" || detail.ID == nil || *detail.ID != 77 {
		t.Fatalf("专辑详情不符: %+v", detail)
	}
	if len(detail.Artists) != 1 || detail.Artists[0].Name != "歌手" {
		t.Fatalf("专辑歌手不符: %+v", detail.Artists)
	}
	ep := c.endpoints[0]
	if ep.Path != "/kmr/v2/albums" || ep.Method != "POST" || ep.Router != "openapi.kugou.com" {
		t.Fatalf("专辑详情端点不符: %+v", ep)
	}
}

func TestAlbumDetailEmptyDataReturnsNil(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[]}`)}}
	s := NewAlbum(st, c)

	detail, err := s.Detail(context.Background(), 77)
	if err != nil {
		t.Fatal(err)
	}
	if detail != nil {
		t.Fatalf("空 data 应返回 nil，实际 %+v", detail)
	}
}

func TestAlbumSongsMapsToSearchSong(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(albumSongsJSON)}}
	s := NewAlbum(st, c)

	page, err := s.Songs(context.Background(), 77, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if page == nil || len(page.Items) != 2 {
		t.Fatalf("曲目页不符: %+v", page)
	}
	if page.Items[0].ID != "1001" || page.Items[0].Title != "第一首" || page.Items[0].Hash != "H1" {
		t.Fatalf("曲目映射不符: %+v", page.Items[0])
	}
	if page.Items[0].DurationMS == nil || *page.Items[0].DurationMS != 180000 {
		t.Fatalf("时长不符: %v", page.Items[0].DurationMS)
	}
	if page.Items[0].Metadata.Rights == nil {
		t.Fatal("metadata 应随曲目映射")
	}
	if page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 30 ||
		page.Total == nil || *page.Total != 3 {
		t.Fatalf("分页信息不符: %+v", page)
	}
	ep := c.endpoints[0]
	if ep.Path != "/v1/album_audio/lite" || ep.Method != "POST" {
		t.Fatalf("专辑曲目端点不符: %+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("请求体不是合法 JSON: %v", err)
	}
	if body["album_id"] != "77" || body["page"] != float64(1) || body["pagesize"] != float64(30) {
		t.Fatalf("请求体不符: %v", body)
	}
}

func TestAlbumSongsNormalizesPage(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(albumSongsJSON)}}
	s := NewAlbum(st, c)

	// page=0 → 1；pageSize=0 → 30。
	page, err := s.Songs(context.Background(), 77, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 30 {
		t.Fatalf("零值应归一化为 1/30，实际 %+v", page)
	}
	var body map[string]any
	if err := json.Unmarshal(c.endpoints[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["page"] != float64(1) || body["pagesize"] != float64(30) {
		t.Fatalf("零值请求体不符: %v", body)
	}

	// pageSize 超上限 → 100（端点只接受 1..=100）。
	c2 := &fakeClient{responses: [][]byte{[]byte(albumSongsJSON)}}
	s2 := NewAlbum(st, c2)
	page, err = s2.Songs(context.Background(), 77, 3, 500)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page == nil || *page.Page != 3 || page.PageSize == nil || *page.PageSize != 100 {
		t.Fatalf("超上限应夹到 100，实际 %+v", page)
	}
	if err := json.Unmarshal(c2.endpoints[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["page"] != float64(3) || body["pagesize"] != float64(100) {
		t.Fatalf("超上限请求体不符: %v", body)
	}
}

func TestAlbumSongsEmptyResult(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{"total":0,"songs":[]}}`)}}
	s := NewAlbum(st, c)

	page, err := s.Songs(context.Background(), 77, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("空结果应为非 nil 空切片，实际 %+v", page.Items)
	}
	if page.Total == nil || *page.Total != 0 {
		t.Fatalf("空结果分页不符: %+v", page)
	}
}

func TestAlbumEndpointErrorPassesThrough(t *testing.T) {
	st := openStore(t)
	sentinel := errors.New("transport failed")
	c := &fakeClient{err: sentinel}
	s := NewAlbum(st, c)

	if _, err := s.Detail(context.Background(), 77); !errors.Is(err, sentinel) {
		t.Fatalf("详情错误应透传，实际 %v", err)
	}
	if _, err := s.Songs(context.Background(), 77, 1, 30); !errors.Is(err, sentinel) {
		t.Fatalf("曲目错误应透传，实际 %v", err)
	}
}

func TestAlbumBusinessErrorPassesThrough(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":0,"error_code":31000,"data":[]}`),
		[]byte(`{"status":0,"error_code":31001,"data":{"songs":[]}}`),
	}}
	s := NewAlbum(st, c)

	_, err := s.Detail(context.Background(), 77)
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindBusiness {
		t.Fatalf("详情应透传业务错误，实际 %v", err)
	}
	if _, err := s.Songs(context.Background(), 77, 1, 30); err == nil {
		t.Fatal("曲目业务失败应报错")
	}
}

func TestAlbumIDZeroSkipsRequest(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(albumDetailJSON)}}
	s := NewAlbum(st, c)

	if _, err := s.Detail(context.Background(), 0); err == nil {
		t.Fatal("ID=0 应报错")
	}
	if _, err := s.Songs(context.Background(), 0, 1, 30); err == nil {
		t.Fatal("ID=0 应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("ID=0 不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestAlbumReady(t *testing.T) {
	c := &fakeClient{}
	if _, err := NewAlbum(nil, c).Detail(context.Background(), 1); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := openStore(t)
	if _, err := NewAlbum(st, nil).Detail(context.Background(), 1); err == nil {
		t.Fatal("缺客户端应报错")
	}
	if _, err := NewAlbum(st, nil).Songs(context.Background(), 1, 1, 30); err == nil {
		t.Fatal("缺客户端时曲目应报错")
	}
}

// 断言映射结果可直接放进播放队列。
func TestAlbumSongsFeedsQueue(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(albumSongsJSON)}}
	s := NewAlbum(st, c)

	page, err := s.Songs(context.Background(), 77, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	q := NewQueue(page.Items...)
	if got, ok := q.Current(); !ok || got.ID != page.Items[0].ID {
		t.Fatalf("队列首项不符: %+v", got)
	}
	if page.Items[0].SongSummary.ID == "" {
		t.Fatal("SearchSong 内嵌摘要不应为空")
	}
}

const albumAudiosJSON = `{"status":1,"error_code":0,"data":{
	"album_info":{"album_id":"77","album_name":"测试专辑","album_audios_timelength":3600000,
	 "album_tags":[{"desc":"流行","type":3}],"grade_count":12},
	"song_data":{"total":1,"extra":{"disc_cnt":2},"song_list":[
	  {"base":{"album_id":"77","album_audio_id":"1001","audio_name":"第一首"},
	   "audio_info":{"hash":"H1","duration":180000},
	   "album_info":{"album_name":"测试专辑","cover":"https://img/{size}/a.jpg"},
	   "authors":[{"author_id":5,"author_name":"歌手"}]}]}}}`

func TestAlbumAudiosAndCategories(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(albumAudiosJSON),
		[]byte(`{"status":1,"error_code":0,"data":[{"album_id":77,"category":2}]}`),
	}}
	s := NewAlbum(st, c)

	audios, err := s.Audios(context.Background(), 77, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if audios.Detail == nil || audios.Detail.DurationMS == nil || *audios.Detail.DurationMS != 3600000 {
		t.Fatalf("audios detail: %+v", audios.Detail)
	}
	if len(audios.Page.Items) != 1 || audios.Page.Items[0].Song.Title != "第一首" {
		t.Fatalf("audios tracks: %+v", audios.Page.Items)
	}

	cats, err := s.Categories(context.Background(), []uint64{77})
	if err != nil {
		t.Fatal(err)
	}
	if cats["77"] != 2 {
		t.Fatalf("categories: %+v", cats)
	}
}
