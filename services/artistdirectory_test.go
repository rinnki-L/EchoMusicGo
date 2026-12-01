package services

// 歌手分类目录（artist_lists）编排测试：映射、筛选项回传、非法分类拒绝。

import (
	"context"
	"strings"
	"testing"

	"probe/apierr"
)

const artistDirectoryJSON = `{"status":1,"errcode":0,"data":{
	"timestamp":1700000000,
	"info":[
		{"title":"华语男歌手","singer":[
			{"singerid":5,"singername":"周杰伦","imgurl":"https://img.example/{size}/a.jpg",
			 "albumcount":20,"songcount":300,"fanscount":1000,"mvcount":5,
			 "intro":"华语歌手","is_settled":1,"heat":99,"heatoffset":2,"sortoffset":-1},
			{"singerid":0,"singername":"","imgurl":""}
		]},
		{"title":"空分组","singer":[]}
	],
	"enu_list":{
		"types":[{"key":1,"value":"流行","musician":"0"},{"key":2,"value":"摇滚","musician":"3"}],
		"sextypes":[{"key":0,"value":"全部"},{"key":1,"value":"男"}]
	}
}}`

func TestArtistDirectoryMapsGroupsAndFilters(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(artistDirectoryJSON)}}
	dir, err := NewArtistDirectory(st, c).Directory(context.Background(), 1, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(dir.Groups) != 1 {
		t.Fatalf("空分组应被丢弃，实际 %d 组", len(dir.Groups))
	}
	group := dir.Groups[0]
	if group.Label != "华语男歌手" || len(group.Artists) != 1 {
		t.Fatalf("分组不符: %+v", group)
	}
	card := group.Artists[0]
	if card.ID != 5 || card.Name != "周杰伦" || card.CoverURL != "https://img.example/240/a.jpg" {
		t.Fatalf("歌手卡不符: %+v", card)
	}
	if card.SongCount == nil || *card.SongCount != 300 || card.Fans == nil || *card.Fans != 1000 {
		t.Fatalf("歌手计数不符: %+v", card)
	}
	if card.Introduction != "华语歌手" {
		t.Fatalf("简介不符: %q", card.Introduction)
	}

	if len(dir.SexFilters) != 2 || dir.SexFilters[1].Label != "男" || dir.SexFilters[1].Sex != 1 {
		t.Fatalf("性别筛选不符: %+v", dir.SexFilters)
	}
	if len(dir.TypeFilters) != 2 {
		t.Fatalf("类型筛选不符: %+v", dir.TypeFilters)
	}
	if dir.TypeFilters[1].Category != 2 || dir.TypeFilters[1].Musician != 3 {
		t.Fatalf("musician 应按服务端值回传: %+v", dir.TypeFilters[1])
	}

	ep := c.endpoints[0]
	if ep.Path != "/ocean/v6/singer/list" || ep.Method != "GET" {
		t.Fatalf("端点不符: %+v", ep)
	}
	if ep.Params["sextype"] != "1" || ep.Params["type"] != "2" || ep.Params["musician"] != "3" {
		t.Fatalf("筛选参数不符: %+v", ep.Params)
	}
	if ep.Params["showtype"] != "2" || ep.Params["hotsize"] != "100" {
		t.Fatalf("固定参数应按上游填: %+v", ep.Params)
	}
}

func TestArtistDirectoryRejectsInvalidFilter(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{}
	_, err := NewArtistDirectory(st, c).Directory(context.Background(), 9, 0, 0)
	if err == nil {
		t.Fatal("sex 越界应报错")
	}
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("应为 input 错误，实际 %T %v", err, err)
	}
	if len(c.endpoints) != 0 {
		t.Fatal("参数非法不应发请求")
	}
	if strings.Contains(err.Error(), "http") {
		t.Fatal("错误文本不应包含地址")
	}
}

func TestArtistDirectoryEmptyData(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"errcode":0,"data":null}`)}}
	dir, err := NewArtistDirectory(st, c).Directory(context.Background(), 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if dir == nil || len(dir.Groups) != 0 || len(dir.SexFilters) != 0 {
		t.Fatalf("空 data 应返回空目录: %+v", dir)
	}
}
