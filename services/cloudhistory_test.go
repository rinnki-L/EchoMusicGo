package services

// 云端播放历史（user_history）编排测试：字段映射、游标语义、登录校验。

import (
	"context"
	"strings"
	"testing"
	"time"

	"probe/apierr"
)

const cloudHistoryJSON = `{"status":1,"error_code":0,"data":{
	"userid":"900001","bp":"CURSOR2","has_more":true,"songs":[
		{"mxid":"32100650","ot":1700000000,"pc":5,"info":{
			"name":"晴天","singername":"周杰伦","hash":"H1","timelen":269000,
			"bitrate":320,"cover":"https://img.example/{size}/c.jpg",
			"mixsongid":"32100650","album_id":"77","audio_id":"9001",
			"albuminfo":{"name":"叶惠美"}}},
		{"mxid":"","ot":0,"info":{"name":"无 ID 的歌","singername":"","hash":"H2"}}
	]}}`

func TestCloudHistoryPageMapsItems(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(cloudHistoryJSON)}}
	page, err := NewCloudHistory(st, c).Page(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("应有 2 条记录，实际 %d", len(page.Items))
	}
	first := page.Items[0]
	if first.Song.ID != "32100650" || first.Song.Title != "晴天" || first.Song.Hash != "H1" {
		t.Fatalf("歌曲映射不符: %+v", first.Song)
	}
	if len(first.Song.Artists) != 1 || first.Song.Artists[0].Name != "周杰伦" {
		t.Fatalf("歌手映射不符: %+v", first.Song.Artists)
	}
	if first.Song.AlbumTitle == nil || *first.Song.AlbumTitle != "叶惠美" || first.Song.AlbumID != "77" {
		t.Fatalf("专辑映射不符: %+v", first.Song)
	}
	if first.Song.CoverURL != "https://img.example/240/c.jpg" {
		t.Fatalf("封面应替换 {size}：%q", first.Song.CoverURL)
	}
	if first.Song.AudioID == nil || *first.Song.AudioID != 9001 {
		t.Fatalf("audio_id 应解析成数字：%+v", first.Song.AudioID)
	}
	if first.PlayCount == nil || *first.PlayCount != 5 {
		t.Fatalf("播放次数不符: %+v", first.PlayCount)
	}
	if !first.PlayedAt.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("播放时间不符: %v", first.PlayedAt)
	}
	if page.Cursor != "CURSOR2" || !page.HasMore {
		t.Fatalf("游标/更多标记不符: cursor=%q hasMore=%v", page.Cursor, page.HasMore)
	}

	// 第二条缺 mixsongid/mxid：Song.ID 为空（界面据此标不可播放），不 panic。
	second := page.Items[1]
	if second.Song.ID != "" || second.Song.Title != "无 ID 的歌" || len(second.Song.Artists) != 0 {
		t.Fatalf("残缺记录映射不符: %+v", second.Song)
	}
	if !second.PlayedAt.IsZero() {
		t.Fatalf("ot=0 应保持零值时间，实际 %v", second.PlayedAt)
	}
}

func TestCloudHistoryCursorOnlySentWhenGiven(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(cloudHistoryJSON), []byte(cloudHistoryJSON),
	}}
	svc := NewCloudHistory(st, c)

	if _, err := svc.Page(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	firstBody := string(c.endpoints[0].Body)
	if strings.Contains(firstBody, `"bp"`) {
		t.Fatalf("首页不应写入 bp：%s", firstBody)
	}

	if _, err := svc.Page(context.Background(), "CURSOR2"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(c.endpoints[1].Body), `"bp":"CURSOR2"`) {
		t.Fatalf("给定游标应原样回显：%s", c.endpoints[1].Body)
	}
	if c.endpoints[1].Path != "/playhistory/v1/get_songs" {
		t.Fatalf("端点路径不符: %s", c.endpoints[1].Path)
	}
}

func TestCloudHistoryNoCursorMeansNoMore(t *testing.T) {
	st := loginStore(t)
	// has_more=true 但没有游标：收敛为「没有下一页」，避免用空游标重复请求。
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{
		"userid":"1","has_more":true,"bp":null,"songs":[]
	}}`)}}
	page, err := NewCloudHistory(st, c).Page(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if page.HasMore || page.Cursor != "" {
		t.Fatalf("无游标时应收敛：hasMore=%v cursor=%q", page.HasMore, page.Cursor)
	}
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("空页应是空切片: %+v", page.Items)
	}
}

func TestCloudHistoryRequiresLogin(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{}
	_, err := NewCloudHistory(st, c).Page(context.Background(), "")
	if _, ok := err.(*apierr.ApiError); !ok {
		t.Fatalf("应为 ApiError，实际 %T", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatal("未登录不应发请求")
	}
}
