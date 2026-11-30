package services

// 「新歌」「新碟」编排的单测：成功 / 空 / 端点报错 / TTL 缓存与克隆。
// 全部走 fakeClient，不碰网络。

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"probe/apierr"
)

const topSongJSON = `{"status":1,"error_code":0,"total":2,"data":[
  {"album_audio_id":"100","album_id":"ALB","hash":"MAIN","songname":"新歌一",
   "album_name":"专辑一","timelength":265000,
   "authors":[{"author_id":5,"author_name":"歌手甲"}],
   "rank_id":"21608","sort":1},
  {"album_audio_id":"101","album_id":"ALB","hash":"MAIN2","songname":"新歌二",
   "album_name":"专辑二","timelength":1000,
   "authors":[{"author_id":6,"author_name":"歌手乙"}]}
]}`

const topAlbumJSON = `{"status":1,"error_code":0,"data":{
  "chn":[{"albumid":"7","albumname":"华语新碟","singername":"歌手甲","imgurl":"c/{size}",
          "publishtime":"2026-11-30","songcount":12}],
  "eur":[],"jpn":null,"kor":[],
  "timestamp":99
}}`

func TestTopNewSongsSuccessAndCache(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &fakeClient{responses: [][]byte{[]byte(topSongJSON), []byte(topSongJSON)}}
	d := NewDiscovery(st, c, func() time.Time { return now })

	songs, err := d.TopNewSongs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 || songs[0].ID != "100" || songs[0].Title != "新歌一" {
		t.Fatalf("新歌映射不符: %+v", songs)
	}
	if songs[0].DurationMS == nil || *songs[0].DurationMS != 265000 {
		t.Fatalf("duration=%v，应精确解码数字字符串", songs[0].DurationMS)
	}
	if len(songs[0].Artists) != 1 || songs[0].Artists[0].Name != "歌手甲" {
		t.Fatalf("歌手映射不符: %+v", songs[0].Artists)
	}
	if ep := c.endpoints[0]; ep.Path != "/musicadservice/container/v1/newsong_publish" || ep.Method != "POST" {
		t.Fatalf("新歌端点不符: %+v", ep)
	}

	// 命中缓存：不再请求，且改返回值不污染缓存。
	songs[0].Title = "被改过"
	again, err := d.TopNewSongs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("TTL 内应命中缓存，实际请求 %d 次", len(c.endpoints))
	}
	if again[0].Title != "新歌一" {
		t.Fatalf("缓存被调用方污染: %q", again[0].Title)
	}

	// 过期后重新请求。
	now = now.Add(defaultDiscoveryTTL + time.Second)
	if _, err := d.TopNewSongs(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("TTL 过期后应重新请求，实际 %d 次", len(c.endpoints))
	}
}

func TestTopNewSongsEmptyAndDedupe(t *testing.T) {
	st := openStore(t)

	// 成功但 0 首：返回空切片，不当错误。
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"total":0,"data":[]}`)}}
	d := NewDiscovery(st, c, nil)
	songs, err := d.TopNewSongs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 0 {
		t.Fatalf("空结果应返回 0 首，实际 %d", len(songs))
	}

	// 缺 data 也是空结果（上游 total/data 在信封顶层，data 可为空）。
	c = &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"total":0}`)}}
	d = NewDiscovery(st, c, nil)
	if songs, err := d.TopNewSongs(context.Background()); err != nil || len(songs) != 0 {
		t.Fatalf("缺 data 应得空结果: songs=%d err=%v", len(songs), err)
	}

	// 空 ID 丢弃、重复 ID 只留首次出现（与云歌单曲目同一口径）。
	c = &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[
	  {"album_audio_id":"","songname":"无 ID"},
	  {"album_audio_id":"9","songname":"首次"},
	  {"album_audio_id":"9","songname":"重复"}
	]}`)}}
	d = NewDiscovery(st, c, nil)
	songs, err = d.TopNewSongs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 1 || songs[0].Title != "首次" {
		t.Fatalf("去重/丢空 ID 不符: %+v", songs)
	}
}

func TestTopNewSongsErrors(t *testing.T) {
	st := openStore(t)

	// 业务失败原样上抛。
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":0,"error_code":20010,"data":[]}`)}}
	d := NewDiscovery(st, c, nil)
	if _, err := d.TopNewSongs(context.Background()); err == nil {
		t.Fatal("业务失败应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindBusiness {
		t.Fatalf("应为 business 错误，实际 %v", err)
	}

	// 传输失败。
	c = &fakeClient{err: errors.New("connection reset")}
	d = NewDiscovery(st, c, nil)
	if _, err := d.TopNewSongs(context.Background()); err == nil {
		t.Fatal("传输失败应报错")
	}

	// 解码失败。
	c = &fakeClient{responses: [][]byte{[]byte(`x`)}}
	d = NewDiscovery(st, c, nil)
	if _, err := d.TopNewSongs(context.Background()); err == nil {
		t.Fatal("坏 JSON 应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindDecode {
		t.Fatalf("应为 decode 错误，实际 %v", err)
	}

	// 失败不写缓存：下一次请求仍然发出去。
	c = &fakeClient{responses: [][]byte{[]byte(`{"status":0,"error_code":2,"data":[]}`), []byte(topSongJSON)}}
	d = NewDiscovery(st, c, nil)
	if _, err := d.TopNewSongs(context.Background()); err == nil {
		t.Fatal("首次应失败")
	}
	if _, err := d.TopNewSongs(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("失败不应缓存，实际请求 %d 次", len(c.endpoints))
	}
}

func TestTopNewSongsRequiresClient(t *testing.T) {
	d := NewDiscovery(openStore(t), nil, nil)
	if _, err := d.TopNewSongs(context.Background()); err == nil {
		t.Fatal("缺客户端应报错")
	}
}

func TestTopNewAlbumsRegionsAndCache(t *testing.T) {
	st := openStore(t)
	now := time.Unix(1_700_000_000, 0)
	c := &fakeClient{responses: [][]byte{[]byte(topAlbumJSON)}}
	d := NewDiscovery(st, c, func() time.Time { return now })

	regions, err := d.TopNewAlbums(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// 固定四个地区、固定顺序（chn/eur/jpn/kor），空地区也保留。
	if len(regions) != 4 {
		t.Fatalf("地区数=%d, want 4", len(regions))
	}
	wantOrder := []string{"chn", "eur", "jpn", "kor"}
	for i, key := range wantOrder {
		if regions[i].Key != key {
			t.Fatalf("第 %d 个地区=%q, want %q", i, regions[i].Key, key)
		}
	}
	if len(regions[0].Cards) != 1 {
		t.Fatalf("华语新碟数=%d, want 1", len(regions[0].Cards))
	}
	card := regions[0].Cards[0]
	if card.ID != "7" || card.Title != "华语新碟" || card.Creator != "歌手甲" ||
		card.CoverURL != "c/240" || card.PublishedAt != "2026-11-30" ||
		card.SongCount == nil || *card.SongCount != 12 {
		t.Fatalf("新碟卡片不符: %+v", card)
	}
	for _, region := range regions[1:] {
		if region.Cards == nil {
			t.Fatalf("地区 %s 应为空切片而不是 nil", region.Key)
		}
	}
	if ep := c.endpoints[0]; ep.Path != "/musicadservice/v1/mobile_newalbum_sp" || ep.Method != "POST" {
		t.Fatalf("新碟端点不符: %+v", ep)
	}
	// 上游 body：apiver=20 / page=1 / pagesize=30 / withpriv=1。
	body := string(ep0Body(c))
	for _, want := range []string{`"apiver":20`, `"page":1`, `"pagesize":30`, `"withpriv":1`} {
		if !strings.Contains(body, want) {
			t.Fatalf("新碟 body 缺 %s: %s", want, body)
		}
	}

	// 命中缓存并克隆：改返回值不污染缓存。
	regions[0].Cards[0].Title = "被改过"
	again, err := d.TopNewAlbums(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("应命中缓存，实际 %d 次", len(c.endpoints))
	}
	if again[0].Cards[0].Title != "华语新碟" {
		t.Fatalf("缓存被调用方污染: %q", again[0].Cards[0].Title)
	}
}

// ep0Body 返回第一次请求的 body，测试断言用。
func ep0Body(c *fakeClient) []byte { return c.endpoints[0].Body }

func TestTopNewAlbumsEmptyAndErrors(t *testing.T) {
	st := openStore(t)

	// 成功但四个地区全空：仍返回四个分组，Cards 为空。
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{}}`)}}
	d := NewDiscovery(st, c, nil)
	regions, err := d.TopNewAlbums(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 4 {
		t.Fatalf("地区数=%d, want 4", len(regions))
	}
	for _, region := range regions {
		if len(region.Cards) != 0 {
			t.Fatalf("地区 %s 应为空，实际 %d 张", region.Key, len(region.Cards))
		}
	}

	// 业务失败。
	c = &fakeClient{responses: [][]byte{[]byte(`{"status":0,"error_code":20010,"data":{}}`)}}
	d = NewDiscovery(st, c, nil)
	if _, err := d.TopNewAlbums(context.Background()); err == nil {
		t.Fatal("业务失败应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindBusiness {
		t.Fatalf("应为 business 错误，实际 %v", err)
	}

	// 传输失败。
	c = &fakeClient{err: errors.New("connection reset")}
	d = NewDiscovery(st, c, nil)
	if _, err := d.TopNewAlbums(context.Background()); err == nil {
		t.Fatal("传输失败应报错")
	}
}

func TestTopNewMusicTTLZeroDisablesCache(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(topSongJSON), []byte(topSongJSON),
		[]byte(topAlbumJSON), []byte(topAlbumJSON),
	}}
	d := NewDiscovery(st, c, nil)
	d.SetTTL(0)

	for i := 0; i < 2; i++ {
		if _, err := d.TopNewSongs(context.Background()); err != nil {
			t.Fatal(err)
		}
		if _, err := d.TopNewAlbums(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.endpoints) != 4 {
		t.Fatalf("禁用缓存后每次都应请求，实际 %d 次", len(c.endpoints))
	}
}
